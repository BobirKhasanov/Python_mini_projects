from sqlalchemy import Select, func, or_, select
from sqlalchemy.ext.asyncio import AsyncSession
from sqlalchemy.orm import selectinload

from app.models.cuisine import Cuisine
from app.models.ingredient import Ingredient
from app.models.recipe import Recipe, RecipeIngredient, RecipeStep, RecipeTag, RecipeTranslation, Tag
from app.models.user_data import Favorite


class RecipeRepository:
    def __init__(self, session: AsyncSession) -> None:
        self.session = session

    def _detail_options(self):
        return (
            selectinload(Recipe.translations),
            selectinload(Recipe.ingredients)
            .selectinload(RecipeIngredient.ingredient)
            .selectinload(Ingredient.translations),
            selectinload(Recipe.steps).selectinload(RecipeStep.translations),
            selectinload(Recipe.tags).selectinload(RecipeTag.tag),
            selectinload(Recipe.cuisine).selectinload(Cuisine.translations),
            selectinload(Recipe.favorites),
        )

    async def get_by_id(self, recipe_id: int, *, published_only: bool = True) -> Recipe | None:
        stmt = select(Recipe).options(*self._detail_options()).where(Recipe.id == recipe_id)
        if published_only:
            stmt = stmt.where(Recipe.is_published.is_(True))
        result = await self.session.execute(stmt)
        return result.scalar_one_or_none()

    async def get_by_slug(self, slug: str, *, published_only: bool = True) -> Recipe | None:
        stmt = select(Recipe).options(*self._detail_options()).where(Recipe.slug == slug)
        if published_only:
            stmt = stmt.where(Recipe.is_published.is_(True))
        result = await self.session.execute(stmt)
        return result.scalar_one_or_none()

    async def list_published(
        self,
        *,
        language: str,
        tag: str | None = None,
        cuisine: str | None = None,
        search: str | None = None,
        limit: int = 20,
        offset: int = 0,
    ) -> tuple[list[Recipe], int]:
        filters = [Recipe.is_published.is_(True)]
        stmt: Select[tuple[Recipe]] = select(Recipe).options(
            selectinload(Recipe.translations),
            selectinload(Recipe.tags).selectinload(RecipeTag.tag),
            selectinload(Recipe.cuisine).selectinload(Cuisine.translations),
            selectinload(Recipe.favorites),
        ).where(*filters)

        if cuisine:
            stmt = stmt.join(Recipe.cuisine).where(Cuisine.slug == cuisine)
        if tag:
            stmt = stmt.join(Recipe.tags).join(Tag).where(Tag.slug == tag)
        if search:
            stmt = stmt.join(Recipe.translations).where(
                RecipeTranslation.language == language,
                or_(
                    RecipeTranslation.name.ilike(f"%{search}%"),
                    RecipeTranslation.description.ilike(f"%{search}%"),
                ),
            )

        count_stmt = select(func.count()).select_from(stmt.order_by(None).subquery())
        total = int((await self.session.execute(count_stmt)).scalar_one())
        result = await self.session.execute(
            stmt.order_by(Recipe.popularity_score.desc(), Recipe.id.asc()).offset(offset).limit(limit)
        )
        return list(result.scalars().unique().all()), total

    async def list_all_with_ingredients(self) -> list[Recipe]:
        stmt = (
            select(Recipe)
            .options(
            selectinload(Recipe.ingredients),
            selectinload(Recipe.translations),
            selectinload(Recipe.tags).selectinload(RecipeTag.tag),
            selectinload(Recipe.cuisine).selectinload(Cuisine.translations),
            selectinload(Recipe.favorites),
            )
            .where(Recipe.is_published.is_(True))
        )
        result = await self.session.execute(stmt)
        return list(result.scalars().unique().all())

    async def list_favorites(self, user_id) -> list[Recipe]:
        stmt = (
            select(Recipe)
            .join(Favorite, Favorite.recipe_id == Recipe.id)
            .options(
                selectinload(Recipe.translations),
                selectinload(Recipe.tags).selectinload(RecipeTag.tag),
                selectinload(Recipe.cuisine).selectinload(Cuisine.translations),
                selectinload(Recipe.favorites),
            )
            .where(Favorite.user_id == user_id, Recipe.is_published.is_(True))
            .order_by(Favorite.created_at.desc())
        )
        result = await self.session.execute(stmt)
        return list(result.scalars().unique().all())
