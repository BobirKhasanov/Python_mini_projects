from decimal import Decimal
from uuid import UUID

from sqlalchemy import select
from sqlalchemy.ext.asyncio import AsyncSession
from sqlalchemy.orm import selectinload

from app.core.exceptions import NotFoundError
from app.models.cuisine import Cuisine, CuisineTranslation
from app.models.ingredient import Ingredient, IngredientTranslation
from app.models.recipe import Recipe, RecipeIngredient
from app.models.user import User
from app.repositories.recipe_repository import RecipeRepository
from app.repositories.user_data_repository import FavoriteRepository
from app.schemas.common import (
    IngredientAmountOut,
    RecipeCardOut,
    RecipeDetailOut,
    RecipeStepOut,
)
from app.services.serving import format_quantity, scale_ingredient


def pick_translation(items: list, language: str, fallback: str = "uz") -> object | None:
    by_lang = {item.language: item for item in items}
    return by_lang.get(language) or by_lang.get(fallback) or by_lang.get("en") or (items[0] if items else None)


class RecipeService:
    def __init__(self, session: AsyncSession) -> None:
        self.session = session
        self.recipes = RecipeRepository(session)
        self.favorites = FavoriteRepository(session)

    async def list_recipes(
        self,
        user: User,
        *,
        tag: str | None,
        cuisine: str | None,
        search: str | None,
        limit: int,
        offset: int,
    ) -> tuple[list[RecipeCardOut], int]:
        rows, total = await self.recipes.list_published(
            language=user.language,
            tag=tag,
            cuisine=cuisine,
            search=search,
            limit=limit,
            offset=offset,
        )
        return [self.to_card(row, user) for row in rows], total

    async def get_detail(self, user: User, slug: str, servings: int | None = None) -> RecipeDetailOut:
        recipe = await self.recipes.get_by_slug(slug)
        if recipe is None:
            raise NotFoundError("RECIPE_NOT_FOUND", "Recipe not found")
        return self.to_detail(recipe, user, servings or recipe.servings)

    async def toggle_favorite(self, user: User, recipe_id: int, favorite: bool) -> bool:
        recipe = await self.recipes.get_by_id(recipe_id)
        if recipe is None:
            raise NotFoundError("RECIPE_NOT_FOUND", "Recipe not found")
        existing = await self.favorites.get(user.id, recipe_id)
        if favorite and existing is None:
            from app.models.user_data import Favorite

            await self.favorites.add(Favorite(user_id=user.id, recipe_id=recipe_id))
            recipe.popularity_score += 1
        if not favorite and existing is not None:
            await self.favorites.delete(existing)
            recipe.popularity_score = max(0, recipe.popularity_score - 1)
        await self.session.commit()
        return favorite

    async def favorites_for(self, user: User) -> list[RecipeCardOut]:
        rows = await self.recipes.list_favorites(user.id)
        return [self.to_card(row, user) for row in rows]

    def to_card(self, recipe: Recipe, user: User) -> RecipeCardOut:
        translation = pick_translation(recipe.translations, user.language)
        cuisine_tr = pick_translation(recipe.cuisine.translations, user.language) if recipe.cuisine else None
        is_favorite = any(fav.user_id == user.id for fav in recipe.favorites)
        return RecipeCardOut(
            id=recipe.id,
            slug=recipe.slug,
            name=getattr(translation, "name", recipe.slug),
            cuisine=getattr(cuisine_tr, "name", ""),
            cuisine_slug=recipe.cuisine.slug if recipe.cuisine else "",
            difficulty=recipe.difficulty,
            total_time_minutes=recipe.total_time_minutes,
            servings=recipe.servings,
            image_url=recipe.image_url,
            is_favorite=is_favorite,
            tags=[item.tag.slug for item in recipe.tags],
        )

    def to_detail(self, recipe: Recipe, user: User, servings: int) -> RecipeDetailOut:
        card = self.to_card(recipe, user)
        translation = pick_translation(recipe.translations, user.language)
        ingredients = []
        for item in sorted(recipe.ingredients, key=lambda row: row.sort_order):
            scaled = scale_ingredient(Decimal(str(item.quantity)), item.unit, recipe.servings, servings)
            name = pick_translation(item.ingredient.translations, user.language)
            ingredients.append(
                IngredientAmountOut(
                    ingredient_id=item.ingredient_id,
                    slug=item.ingredient.slug,
                    name=getattr(name, "name", item.ingredient.slug),
                    emoji=item.ingredient.emoji,
                    quantity=format_quantity(scaled.amount, scaled.unit),
                    quantity_value=float(scaled.amount),
                    unit=scaled.unit,
                    optional=item.optional,
                    sort_order=item.sort_order,
                )
            )
        steps = []
        for step in sorted(recipe.steps, key=lambda row: row.step_number):
            step_tr = pick_translation(step.translations, user.language)
            steps.append(
                RecipeStepOut(
                    id=step.id,
                    step_number=step.step_number,
                    title=getattr(step_tr, "title", ""),
                    description=getattr(step_tr, "description", ""),
                    duration_seconds=step.duration_seconds,
                    timer_required=step.timer_required,
                    image_url=step.image_url,
                )
            )
        card_data = card.model_dump()
        card_data["servings"] = servings
        return RecipeDetailOut(
            **card_data,
            description=getattr(translation, "description", ""),
            prep_time_minutes=recipe.prep_time_minutes,
            cook_time_minutes=recipe.cook_time_minutes,
            ingredients=ingredients,
            steps=steps,
        )


async def list_ingredients(session: AsyncSession, language: str) -> list[Ingredient]:
    result = await session.execute(
        select(Ingredient).options(selectinload(Ingredient.translations)).order_by(Ingredient.slug)
    )
    return list(result.scalars().unique().all())
