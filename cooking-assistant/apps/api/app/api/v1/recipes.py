from fastapi import APIRouter, Depends, Query
from sqlalchemy.ext.asyncio import AsyncSession

from app.core.database import get_db
from app.core.deps import get_current_user
from app.models.ingredient import Ingredient
from app.models.user import User
from app.schemas.common import (
    FavoriteToggleOut,
    IngredientOut,
    RecipeDetailOut,
    RecipeListOut,
)
from app.services.recipes import RecipeService, list_ingredients, pick_translation

router = APIRouter()


@router.get("/recipes", response_model=RecipeListOut)
async def list_recipes(
    tag: str | None = None,
    cuisine: str | None = None,
    search: str | None = None,
    limit: int = Query(default=20, ge=1, le=50),
    offset: int = Query(default=0, ge=0),
    user: User = Depends(get_current_user),
    db: AsyncSession = Depends(get_db),
) -> RecipeListOut:
    items, total = await RecipeService(db).list_recipes(
        user, tag=tag, cuisine=cuisine, search=search, limit=limit, offset=offset
    )
    return RecipeListOut(items=items, total=total, limit=limit, offset=offset)


@router.get("/recipes/{slug}", response_model=RecipeDetailOut)
async def get_recipe(
    slug: str,
    servings: int | None = Query(default=None, ge=1, le=24),
    user: User = Depends(get_current_user),
    db: AsyncSession = Depends(get_db),
) -> RecipeDetailOut:
    return await RecipeService(db).get_detail(user, slug, servings)


@router.post("/recipes/{recipe_id}/favorite", response_model=FavoriteToggleOut)
async def add_favorite(
    recipe_id: int,
    user: User = Depends(get_current_user),
    db: AsyncSession = Depends(get_db),
) -> FavoriteToggleOut:
    await RecipeService(db).toggle_favorite(user, recipe_id, True)
    return FavoriteToggleOut(is_favorite=True)


@router.delete("/recipes/{recipe_id}/favorite", response_model=FavoriteToggleOut)
async def remove_favorite(
    recipe_id: int,
    user: User = Depends(get_current_user),
    db: AsyncSession = Depends(get_db),
) -> FavoriteToggleOut:
    await RecipeService(db).toggle_favorite(user, recipe_id, False)
    return FavoriteToggleOut(is_favorite=False)


@router.get("/favorites")
async def favorites(user: User = Depends(get_current_user), db: AsyncSession = Depends(get_db)):
    return await RecipeService(db).favorites_for(user)


@router.get("/ingredients", response_model=list[IngredientOut])
async def ingredients(user: User = Depends(get_current_user), db: AsyncSession = Depends(get_db)):
    rows = await list_ingredients(db, user.language)
    return [
        IngredientOut(
            id=item.id,
            slug=item.slug,
            name=getattr(pick_translation(item.translations, user.language), "name", item.slug),
            emoji=item.emoji,
            default_unit=item.default_unit,
        )
        for item in rows
    ]
