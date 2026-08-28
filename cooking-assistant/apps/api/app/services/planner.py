from datetime import date, timedelta
from decimal import Decimal

from sqlalchemy.ext.asyncio import AsyncSession

from app.core.constants import MealType
from app.core.exceptions import NotFoundError, ValidationFailedError
from sqlalchemy import select

from app.models.user import User
from app.models.user_data import Favorite, MealPlan, UserInventory
from app.repositories.recipe_repository import RecipeRepository
from app.repositories.user_data_repository import InventoryRepository, MealPlanRepository
from app.services.matching import RecipeIngredientMatch, RecipeMatchInput, match_recipes
from app.services.serving import scale_ingredient
from app.services.shopping import LineItem


class MealPlanService:
    def __init__(self, session: AsyncSession) -> None:
        self.session = session
        self.plans = MealPlanRepository(session)
        self.recipes = RecipeRepository(session)

    async def week(self, user: User, start: date) -> list[MealPlan]:
        end = start + timedelta(days=6)
        return await self.plans.list_range(user.id, start, end)

    async def upsert(self, user: User, day: date, meal_type: str, recipe_id: int | None) -> MealPlan | None:
        if meal_type not in {item.value for item in MealType}:
            raise ValidationFailedError("Invalid meal type")
        existing = await self.plans.get_slot(user.id, day, meal_type)
        if recipe_id is None:
            if existing is not None:
                await self.session.delete(existing)
                await self.session.commit()
            return None
        recipe = await self.recipes.get_by_id(recipe_id)
        if recipe is None:
            raise NotFoundError("RECIPE_NOT_FOUND", "Recipe not found")
        if existing is None:
            existing = MealPlan(user_id=user.id, date=day, meal_type=meal_type, recipe_id=recipe_id)
            self.session.add(existing)
        else:
            existing.recipe_id = recipe_id
        await self.session.commit()
        return existing

    async def week_ingredients(self, user: User, start: date) -> list[LineItem]:
        rows = await self.week(user, start)
        items: list[LineItem] = []
        for row in rows:
            recipe = await self.recipes.get_by_id(row.recipe_id)
            if recipe is None:
                continue
            for ingredient in recipe.ingredients:
                if ingredient.optional:
                    continue
                scaled = scale_ingredient(
                    Decimal(str(ingredient.quantity)),
                    ingredient.unit,
                    recipe.servings,
                    recipe.servings,
                )
                items.append(
                    LineItem(ingredient_id=ingredient.ingredient_id, quantity=scaled.amount, unit=scaled.unit)
                )
        return items


class InventoryService:
    def __init__(self, session: AsyncSession) -> None:
        self.session = session
        self.inventory = InventoryRepository(session)
        self.recipes = RecipeRepository(session)

    async def set_items(self, user: User, ingredient_ids: list[int]) -> set[int]:
        existing = await self.inventory.list_rows(user.id)
        for row in existing:
            await self.session.delete(row)
        unique_ids = set(ingredient_ids)
        for ingredient_id in unique_ids:
            self.session.add(UserInventory(user_id=user.id, ingredient_id=ingredient_id))
        await self.session.commit()
        return unique_ids

    async def suggestions(self, user: User):
        available = await self.inventory.list_ids(user.id)
        recipes = await self.recipes.list_all_with_ingredients()
        favorite_rows = await self.session.execute(select(Favorite.recipe_id).where(Favorite.user_id == user.id))
        favorite_ids = set(favorite_rows.scalars().all())
        payload = [
            RecipeMatchInput(
                recipe_id=recipe.id,
                popularity_score=recipe.popularity_score,
                preferred=recipe.id in favorite_ids,
                ingredients=[
                    RecipeIngredientMatch(ingredient_id=item.ingredient_id, optional=item.optional)
                    for item in recipe.ingredients
                ],
            )
            for recipe in recipes
        ]
        ranked = match_recipes(payload, available)
        by_id = {recipe.id: recipe for recipe in recipes}
        return ranked, by_id, available
