from __future__ import annotations

import asyncio

from sqlalchemy import select
from sqlalchemy.ext.asyncio import AsyncSession

from app.core.logging import configure_logging, get_logger
from app.core.database import Base, SessionLocal, engine
from app.models import (
    Cuisine,
    CuisineTranslation,
    Ingredient,
    IngredientTranslation,
    Recipe,
    RecipeIngredient,
    RecipeStep,
    RecipeStepTranslation,
    RecipeTag,
    RecipeTranslation,
    Tag,
)
from app.seed.catalog import INGREDIENTS, TAGS
from app.seed.recipes import RECIPES

configure_logging()
logger = get_logger("seed")


async def _ensure_schema() -> None:
    async with engine.begin() as conn:
        await conn.run_sync(Base.metadata.create_all)


async def seed(session: AsyncSession) -> None:
    cuisine = (await session.execute(select(Cuisine).where(Cuisine.slug == "uzbek"))).scalar_one_or_none()
    if cuisine is None:
        cuisine = Cuisine(slug="uzbek", country_code="UZ")
        session.add(cuisine)
        await session.flush()
        session.add_all(
            [
                CuisineTranslation(cuisine_id=cuisine.id, language="uz", name="O'zbek oshxonasi"),
                CuisineTranslation(cuisine_id=cuisine.id, language="ru", name="Узбекская кухня"),
                CuisineTranslation(cuisine_id=cuisine.id, language="en", name="Uzbek cuisine"),
            ]
        )

    tag_ids: dict[str, int] = {}
    for slug in TAGS:
        tag = (await session.execute(select(Tag).where(Tag.slug == slug))).scalar_one_or_none()
        if tag is None:
            tag = Tag(slug=slug)
            session.add(tag)
            await session.flush()
        tag_ids[slug] = tag.id

    ingredient_ids: dict[str, int] = {}
    for item in INGREDIENTS:
        row = (await session.execute(select(Ingredient).where(Ingredient.slug == item["slug"]))).scalar_one_or_none()
        if row is None:
            row = Ingredient(slug=item["slug"], default_unit=item["unit"], emoji=item.get("emoji"))
            session.add(row)
            await session.flush()
            for language, name in item["names"].items():
                session.add(IngredientTranslation(ingredient_id=row.id, language=language, name=name))
        ingredient_ids[item["slug"]] = row.id

    for recipe_data in RECIPES:
        existing = (
            await session.execute(select(Recipe).where(Recipe.slug == recipe_data["slug"]))
        ).scalar_one_or_none()
        if existing is not None:
            continue
        recipe = Recipe(
            cuisine_id=cuisine.id,
            slug=recipe_data["slug"],
            difficulty=recipe_data["difficulty"],
            prep_time_minutes=recipe_data["prep"],
            cook_time_minutes=recipe_data["cook"],
            total_time_minutes=recipe_data["prep"] + recipe_data["cook"],
            servings=recipe_data["servings"],
            image_url=recipe_data["image_url"],
            is_published=True,
            popularity_score=10 if "popular" in recipe_data["tags"] else 3,
        )
        session.add(recipe)
        await session.flush()
        for language in ("uz", "ru", "en"):
            session.add(
                RecipeTranslation(
                    recipe_id=recipe.id,
                    language=language,
                    name=recipe_data["names"][language],
                    description=recipe_data["descriptions"][language],
                )
            )
        for order, (slug, quantity, unit, optional) in enumerate(recipe_data["ingredients"], start=1):
            if slug not in ingredient_ids:
                raise RuntimeError(f"Unknown ingredient slug: {slug}")
            session.add(
                RecipeIngredient(
                    recipe_id=recipe.id,
                    ingredient_id=ingredient_ids[slug],
                    quantity=quantity,
                    unit=unit,
                    optional=optional,
                    sort_order=order,
                )
            )
        for number, step in enumerate(recipe_data["steps"], start=1):
            row = RecipeStep(
                recipe_id=recipe.id,
                step_number=number,
                duration_seconds=step["duration_seconds"],
                timer_required=step["timer_required"],
            )
            session.add(row)
            await session.flush()
            for language in ("uz", "ru", "en"):
                session.add(
                    RecipeStepTranslation(
                        step_id=row.id,
                        language=language,
                        title=step["titles"][language],
                        description=step["descriptions"][language],
                    )
                )
        for tag_slug in recipe_data["tags"]:
            session.add(RecipeTag(recipe_id=recipe.id, tag_id=tag_ids[tag_slug]))
        logger.info("seeded_recipe", slug=recipe.slug)

    await session.commit()


async def main() -> None:
    await _ensure_schema()
    async with SessionLocal() as session:
        await seed(session)
    logger.info("seed_complete")


if __name__ == "__main__":
    asyncio.run(main())
