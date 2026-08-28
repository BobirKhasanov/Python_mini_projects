from datetime import datetime, timezone
from uuid import UUID

from sqlalchemy.ext.asyncio import AsyncSession

from app.core.constants import CookingSessionStatus, TimerStatus
from app.core.exceptions import NotFoundError, ValidationFailedError
from app.models.cooking import CookingSession, CookingTimer
from app.models.user import User
from app.repositories.recipe_repository import RecipeRepository
from app.repositories.user_data_repository import CookingRepository
from app.schemas.common import CookingSessionOut, TimerOut
from app.services import timer as timer_logic
from app.services.timer import TimerState


class CookingService:
    def __init__(self, session: AsyncSession) -> None:
        self.session = session
        self.cooking = CookingRepository(session)
        self.recipes = RecipeRepository(session)

    async def start(self, user: User, recipe_id: int, servings: int) -> CookingSession:
        recipe = await self.recipes.get_by_id(recipe_id)
        if recipe is None:
            raise NotFoundError("RECIPE_NOT_FOUND", "Recipe not found")
        active = await self.cooking.active_for_user(user.id)
        if active is not None:
            active.status = CookingSessionStatus.ABANDONED
        row = CookingSession(
            user_id=user.id,
            recipe_id=recipe.id,
            servings=servings,
            current_step=1,
            status=CookingSessionStatus.IN_PROGRESS,
        )
        self.session.add(row)
        await self.session.commit()
        return await self.cooking.get_session(row.id, user.id)  # type: ignore[return-value]

    async def get(self, user: User, session_id: UUID) -> CookingSession:
        row = await self.cooking.get_session(session_id, user.id)
        if row is None:
            raise NotFoundError("COOKING_SESSION_NOT_FOUND", "Cooking session not found")
        return row

    async def active(self, user: User) -> CookingSession | None:
        return await self.cooking.active_for_user(user.id)

    async def next_step(self, user: User, session_id: UUID) -> CookingSession:
        row = await self.get(user, session_id)
        recipe = await self.recipes.get_by_id(row.recipe_id)
        if recipe is None:
            raise NotFoundError("RECIPE_NOT_FOUND", "Recipe not found")
        total = len(recipe.steps)
        if row.current_step >= total:
            row.status = CookingSessionStatus.COMPLETED
            row.completed_at = datetime.now(timezone.utc)
        else:
            row.current_step += 1
        await self.session.commit()
        return await self.get(user, session_id)

    async def start_timer(
        self,
        user: User,
        session_id: UUID,
        *,
        step_id: int | None,
        name: str | None,
        duration_seconds: int | None,
    ) -> CookingTimer:
        row = await self.get(user, session_id)
        recipe = await self.recipes.get_by_id(row.recipe_id)
        duration = duration_seconds
        timer_name = name or "Timer"
        if step_id is not None:
            step = next((item for item in recipe.steps if item.id == step_id), None) if recipe else None
            if step is None:
                raise NotFoundError("STEP_NOT_FOUND", "Cooking step not found")
            if not duration:
                duration = step.duration_seconds
            if not name:
                from app.services.recipes import pick_translation

                translation = pick_translation(step.translations, user.language)
                timer_name = getattr(translation, "title", f"Step {step.step_number}")
        if not duration:
            raise ValidationFailedError("Timer duration is required")
        state = timer_logic.start_timer(duration)
        timer = CookingTimer(
            session_id=row.id,
            step_id=step_id,
            name=timer_name,
            duration_seconds=state.duration_seconds,
            remaining_ms=state.remaining_ms,
            ends_at=state.ends_at,
            status=state.status,
            notified=False,
        )
        self.session.add(timer)
        await self.session.commit()
        await self.session.refresh(timer)
        return timer

    async def apply_timer_action(self, user: User, timer_id: UUID, action: str) -> CookingTimer:
        from sqlalchemy import select

        result = await self.session.execute(
            select(CookingTimer).where(CookingTimer.id == timer_id)
        )
        timer = result.scalar_one_or_none()
        if timer is None:
            raise NotFoundError("TIMER_NOT_FOUND", "Timer not found")
        session = await self.get(user, timer.session_id)
        if session is None:
            raise NotFoundError("TIMER_NOT_FOUND", "Timer not found")
        state = TimerState(
            status=timer.status,
            duration_seconds=timer.duration_seconds,
            remaining_ms=timer.remaining_ms,
            ends_at=timer.ends_at,
            notified=timer.notified,
        )
        if action == "pause":
            state = timer_logic.pause_timer(state)
        elif action == "resume":
            state = timer_logic.resume_timer(state)
        elif action == "cancel":
            state = timer_logic.cancel_timer(state)
        elif action == "complete":
            state = timer_logic.complete_timer(state)
        else:
            raise ValidationFailedError("Unknown timer action")
        timer.status = state.status
        timer.remaining_ms = state.remaining_ms
        timer.ends_at = state.ends_at
        timer.notified = state.notified
        await self.session.commit()
        await self.session.refresh(timer)
        return timer

    def serialize_session(self, row: CookingSession, total_steps: int) -> CookingSessionOut:
        now = datetime.now(timezone.utc)
        timers = []
        for timer in row.timers:
            state = TimerState(
                status=timer.status,
                duration_seconds=timer.duration_seconds,
                remaining_ms=timer.remaining_ms,
                ends_at=timer.ends_at,
                notified=timer.notified,
            )
            timers.append(
                TimerOut(
                    id=timer.id,
                    name=timer.name,
                    status=timer.status,
                    duration_seconds=timer.duration_seconds,
                    remaining_ms=timer_logic.remaining_ms(state, now),
                    ends_at=timer.ends_at,
                    step_id=timer.step_id,
                )
            )
        return CookingSessionOut(
            id=row.id,
            recipe_id=row.recipe_id,
            recipe_slug=row.recipe.slug if row.recipe else "",
            servings=row.servings,
            current_step=row.current_step,
            total_steps=total_steps,
            status=row.status,
            timers=timers,
        )
