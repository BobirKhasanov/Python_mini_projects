from uuid import UUID

from fastapi import APIRouter, Depends
from sqlalchemy.ext.asyncio import AsyncSession

from app.core.database import get_db
from app.core.deps import get_current_user
from app.core.exceptions import NotFoundError
from app.models.user import User
from app.schemas.common import CookingSessionCreate, CookingSessionOut, TimerCreate
from app.services.cooking import CookingService

router = APIRouter()


async def _out(db: AsyncSession, service: CookingService, user: User, session) -> CookingSessionOut:
    recipe = await service.recipes.get_by_id(session.recipe_id)
    if recipe is None:
        raise NotFoundError("RECIPE_NOT_FOUND", "Recipe not found")
    return service.serialize_session(session, len(recipe.steps))


@router.post("/cooking-sessions", response_model=CookingSessionOut)
async def start_cooking(
    body: CookingSessionCreate,
    user: User = Depends(get_current_user),
    db: AsyncSession = Depends(get_db),
) -> CookingSessionOut:
    service = CookingService(db)
    session = await service.start(user, body.recipe_id, body.servings)
    return await _out(db, service, user, session)


@router.get("/cooking-sessions/active", response_model=CookingSessionOut | None)
async def active_session(
    user: User = Depends(get_current_user),
    db: AsyncSession = Depends(get_db),
) -> CookingSessionOut | None:
    service = CookingService(db)
    session = await service.active(user)
    if session is None:
        return None
    return await _out(db, service, user, session)


@router.get("/cooking-sessions/{session_id}", response_model=CookingSessionOut)
async def get_session(
    session_id: UUID,
    user: User = Depends(get_current_user),
    db: AsyncSession = Depends(get_db),
) -> CookingSessionOut:
    service = CookingService(db)
    session = await service.get(user, session_id)
    return await _out(db, service, user, session)


@router.post("/cooking-sessions/{session_id}/next", response_model=CookingSessionOut)
async def next_step(
    session_id: UUID,
    user: User = Depends(get_current_user),
    db: AsyncSession = Depends(get_db),
) -> CookingSessionOut:
    service = CookingService(db)
    session = await service.next_step(user, session_id)
    return await _out(db, service, user, session)


@router.post("/cooking-sessions/{session_id}/timers")
async def create_timer(
    session_id: UUID,
    body: TimerCreate,
    user: User = Depends(get_current_user),
    db: AsyncSession = Depends(get_db),
):
    service = CookingService(db)
    await service.start_timer(
        user,
        session_id,
        step_id=body.step_id,
        name=body.name,
        duration_seconds=body.duration_seconds,
    )
    session = await service.get(user, session_id)
    return await _out(db, service, user, session)


@router.post("/timers/{timer_id}/{action}")
async def timer_action(
    timer_id: UUID,
    action: str,
    user: User = Depends(get_current_user),
    db: AsyncSession = Depends(get_db),
):
    service = CookingService(db)
    timer = await service.apply_timer_action(user, timer_id, action)
    session = await service.get(user, timer.session_id)
    return await _out(db, service, user, session)
