from fastapi import APIRouter, Depends
from sqlalchemy import select
from sqlalchemy.ext.asyncio import AsyncSession
from sqlalchemy.orm import selectinload

from app.core.database import get_db
from app.core.deps import get_admin_user
from app.core.exceptions import NotFoundError, ValidationFailedError
from app.models.cuisine import Cuisine
from app.models.recipe import Recipe, RecipeTranslation, Tag
from app.models.user import User
from app.schemas.common import AdminRecipeCreate

router = APIRouter()


@router.get("/admin/recipes")
async def admin_list_recipes(
    _: User = Depends(get_admin_user),
    db: AsyncSession = Depends(get_db),
):
    result = await db.execute(
        select(Recipe).options(selectinload(Recipe.translations), selectinload(Recipe.cuisine)).order_by(Recipe.id)
    )
    recipes = result.scalars().unique().all()
    return [
        {
            "id": recipe.id,
            "slug": recipe.slug,
            "is_published": recipe.is_published,
            "difficulty": recipe.difficulty,
            "names": {tr.language: tr.name for tr in recipe.translations},
        }
        for recipe in recipes
    ]


@router.post("/admin/recipes")
async def admin_create_recipe(
    body: AdminRecipeCreate,
    _: User = Depends(get_admin_user),
    db: AsyncSession = Depends(get_db),
):
    cuisine = (await db.execute(select(Cuisine).where(Cuisine.slug == body.cuisine_slug))).scalar_one_or_none()
    if cuisine is None:
        raise ValidationFailedError("Unknown cuisine")
    recipe = Recipe(
        cuisine_id=cuisine.id,
        slug=body.slug,
        difficulty=body.difficulty,
        prep_time_minutes=body.prep_time_minutes,
        cook_time_minutes=body.cook_time_minutes,
        total_time_minutes=body.prep_time_minutes + body.cook_time_minutes,
        servings=body.servings,
        image_url=body.image_url,
        is_published=body.is_published,
    )
    db.add(recipe)
    await db.flush()
    for language, payload in body.translations.items():
        db.add(
            RecipeTranslation(
                recipe_id=recipe.id,
                language=language,
                name=payload.get("name", body.slug),
                description=payload.get("description", ""),
            )
        )
    if body.tags:
        tags = (await db.execute(select(Tag).where(Tag.slug.in_(body.tags)))).scalars().all()
        from app.models.recipe import RecipeTag

        for tag in tags:
            db.add(RecipeTag(recipe_id=recipe.id, tag_id=tag.id))
    await db.commit()
    return {"id": recipe.id, "slug": recipe.slug}


@router.post("/admin/recipes/{recipe_id}/publish")
async def publish_recipe(
    recipe_id: int,
    published: bool = True,
    _: User = Depends(get_admin_user),
    db: AsyncSession = Depends(get_db),
):
    recipe = await db.get(Recipe, recipe_id)
    if recipe is None:
        raise NotFoundError("RECIPE_NOT_FOUND", "Recipe not found")
    recipe.is_published = published
    await db.commit()
    return {"id": recipe.id, "is_published": recipe.is_published}
