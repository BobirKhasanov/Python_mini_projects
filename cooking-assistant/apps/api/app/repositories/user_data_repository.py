from uuid import UUID

from sqlalchemy import select
from sqlalchemy.ext.asyncio import AsyncSession
from sqlalchemy.orm import selectinload

from app.models.cooking import CookingSession, CookingTimer
from app.models.ingredient import Ingredient
from app.models.user_data import Favorite, MealPlan, ShoppingList, ShoppingListItem, UserInventory


class FavoriteRepository:
    def __init__(self, session: AsyncSession) -> None:
        self.session = session

    async def get(self, user_id: UUID, recipe_id: int) -> Favorite | None:
        result = await self.session.execute(
            select(Favorite).where(Favorite.user_id == user_id, Favorite.recipe_id == recipe_id)
        )
        return result.scalar_one_or_none()

    async def add(self, favorite: Favorite) -> Favorite:
        self.session.add(favorite)
        await self.session.flush()
        return favorite

    async def delete(self, favorite: Favorite) -> None:
        await self.session.delete(favorite)


class ShoppingRepository:
    def __init__(self, session: AsyncSession) -> None:
        self.session = session

    def _options(self):
        return (
            selectinload(ShoppingList.items)
            .selectinload(ShoppingListItem.ingredient)
            .selectinload(Ingredient.translations),
        )

    async def list_for_user(self, user_id: UUID) -> list[ShoppingList]:
        result = await self.session.execute(
            select(ShoppingList)
            .options(*self._options())
            .execution_options(populate_existing=True)
            .where(ShoppingList.user_id == user_id)
            .order_by(ShoppingList.created_at.desc())
        )
        return list(result.scalars().unique().all())

    async def get(self, list_id: UUID, user_id: UUID) -> ShoppingList | None:
        result = await self.session.execute(
            select(ShoppingList)
            .options(*self._options())
            .execution_options(populate_existing=True)
            .where(ShoppingList.id == list_id, ShoppingList.user_id == user_id)
        )
        return result.scalar_one_or_none()


class MealPlanRepository:
    def __init__(self, session: AsyncSession) -> None:
        self.session = session

    async def list_range(self, user_id: UUID, start, end) -> list[MealPlan]:
        result = await self.session.execute(
            select(MealPlan)
            .options(selectinload(MealPlan.recipe))
            .where(MealPlan.user_id == user_id, MealPlan.date >= start, MealPlan.date <= end)
            .order_by(MealPlan.date.asc(), MealPlan.meal_type.asc())
        )
        return list(result.scalars().all())

    async def get_slot(self, user_id: UUID, day, meal_type: str) -> MealPlan | None:
        result = await self.session.execute(
            select(MealPlan).where(
                MealPlan.user_id == user_id,
                MealPlan.date == day,
                MealPlan.meal_type == meal_type,
            )
        )
        return result.scalar_one_or_none()


class InventoryRepository:
    def __init__(self, session: AsyncSession) -> None:
        self.session = session

    async def list_ids(self, user_id: UUID) -> set[int]:
        result = await self.session.execute(
            select(UserInventory.ingredient_id).where(UserInventory.user_id == user_id)
        )
        return set(result.scalars().all())

    async def list_rows(self, user_id: UUID) -> list[UserInventory]:
        result = await self.session.execute(select(UserInventory).where(UserInventory.user_id == user_id))
        return list(result.scalars().all())


class CookingRepository:
    def __init__(self, session: AsyncSession) -> None:
        self.session = session

    async def get_session(self, session_id: UUID, user_id: UUID) -> CookingSession | None:
        result = await self.session.execute(
            select(CookingSession)
            .options(selectinload(CookingSession.timers), selectinload(CookingSession.recipe))
            .where(CookingSession.id == session_id, CookingSession.user_id == user_id)
        )
        return result.scalar_one_or_none()

    async def active_for_user(self, user_id: UUID) -> CookingSession | None:
        result = await self.session.execute(
            select(CookingSession)
            .options(selectinload(CookingSession.timers), selectinload(CookingSession.recipe))
            .where(CookingSession.user_id == user_id, CookingSession.status == "in_progress")
            .order_by(CookingSession.created_at.desc())
        )
        return result.scalars().first()

    async def due_timers(self, now) -> list[CookingTimer]:
        result = await self.session.execute(
            select(CookingTimer)
            .options(selectinload(CookingTimer.session).selectinload(CookingSession.user))
            .where(
                CookingTimer.status == "running",
                CookingTimer.notified.is_(False),
                CookingTimer.ends_at.is_not(None),
                CookingTimer.ends_at <= now,
            )
        )
        return list(result.scalars().unique().all())
