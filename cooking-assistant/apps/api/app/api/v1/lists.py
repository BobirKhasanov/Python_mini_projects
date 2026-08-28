from datetime import date
from uuid import UUID

from fastapi import APIRouter, Depends, Query
from sqlalchemy.ext.asyncio import AsyncSession

from app.core.database import get_db
from app.core.deps import get_current_user
from app.models.user import User
from app.schemas.common import (
    AddRecipeToListRequest,
    IngredientOut,
    InventoryUpdate,
    MealPlanOut,
    MealPlanUpsert,
    ShoppingItemCreate,
    ShoppingListCreate,
    ShoppingListOut,
    SuggestionOut,
)
from app.services.planner import InventoryService, MealPlanService
from app.services.recipes import RecipeService, pick_translation
from app.services.shopping_lists import ShoppingListService, hydrate_list

router = APIRouter()


@router.get("/shopping-lists", response_model=list[ShoppingListOut])
async def list_shopping(
    user: User = Depends(get_current_user),
    db: AsyncSession = Depends(get_db),
) -> list[ShoppingListOut]:
    service = ShoppingListService(db)
    rows = await service.list_all(user)
    result = []
    for row in rows:
        hydrated = await hydrate_list(db, row)
        result.append(service.serialize(hydrated, user.language))
    return result


@router.post("/shopping-lists", response_model=ShoppingListOut)
async def create_shopping(
    body: ShoppingListCreate,
    user: User = Depends(get_current_user),
    db: AsyncSession = Depends(get_db),
) -> ShoppingListOut:
    service = ShoppingListService(db)
    row = await service.create(user, body.name)
    hydrated = await hydrate_list(db, row)
    return service.serialize(hydrated, user.language)


@router.post("/shopping-lists/from-recipe", response_model=ShoppingListOut)
async def add_recipe_ingredients(
    body: AddRecipeToListRequest,
    user: User = Depends(get_current_user),
    db: AsyncSession = Depends(get_db),
) -> ShoppingListOut:
    service = ShoppingListService(db)
    row = await service.add_recipe(user, body.recipe_id, body.servings, body.shopping_list_id)
    hydrated = await hydrate_list(db, row)
    return service.serialize(hydrated, user.language)


@router.post("/shopping-lists/{list_id}/items", response_model=ShoppingListOut)
async def add_item(
    list_id: UUID,
    body: ShoppingItemCreate,
    user: User = Depends(get_current_user),
    db: AsyncSession = Depends(get_db),
) -> ShoppingListOut:
    service = ShoppingListService(db)
    row = await service.add_item(user, list_id, body.ingredient_id, body.quantity, body.unit)
    hydrated = await hydrate_list(db, row)
    return service.serialize(hydrated, user.language)


@router.post("/shopping-lists/{list_id}/items/{item_id}/toggle", response_model=ShoppingListOut)
async def toggle_item(
    list_id: UUID,
    item_id: int,
    completed: bool = True,
    user: User = Depends(get_current_user),
    db: AsyncSession = Depends(get_db),
) -> ShoppingListOut:
    service = ShoppingListService(db)
    row = await service.toggle_item(user, list_id, item_id, completed)
    hydrated = await hydrate_list(db, row)
    return service.serialize(hydrated, user.language)


@router.get("/meal-plans")
async def meal_plans(
    start: date = Query(...),
    user: User = Depends(get_current_user),
    db: AsyncSession = Depends(get_db),
):
    service = MealPlanService(db)
    recipes = RecipeService(db)
    rows = await service.week(user, start)
    result = []
    for row in rows:
        recipe = await recipes.recipes.get_by_id(row.recipe_id)
        card = recipes.to_card(recipe, user) if recipe else None
        result.append(MealPlanOut(id=row.id, date=row.date.isoformat(), meal_type=row.meal_type, recipe=card))
    return result


@router.post("/meal-plans")
async def upsert_meal_plan(
    body: MealPlanUpsert,
    user: User = Depends(get_current_user),
    db: AsyncSession = Depends(get_db),
):
    service = MealPlanService(db)
    day = date.fromisoformat(body.date)
    await service.upsert(user, day, body.meal_type, body.recipe_id)
    return {"ok": True}


@router.post("/meal-plans/shopping-list", response_model=ShoppingListOut)
async def week_to_shopping(
    start: date = Query(...),
    user: User = Depends(get_current_user),
    db: AsyncSession = Depends(get_db),
) -> ShoppingListOut:
    planner = MealPlanService(db)
    shopping = ShoppingListService(db)
    lines = await planner.week_ingredients(user, start)
    lists = await shopping.list_all(user)
    row = await shopping.add_recipe_lines(user, lists[0].id, lines)
    hydrated = await hydrate_list(db, row)
    return shopping.serialize(hydrated, user.language)


@router.post("/inventory")
async def set_inventory(
    body: InventoryUpdate,
    user: User = Depends(get_current_user),
    db: AsyncSession = Depends(get_db),
):
    ids = await InventoryService(db).set_items(user, body.ingredient_ids)
    return {"ingredient_ids": sorted(ids)}


@router.get("/inventory")
async def get_inventory(
    user: User = Depends(get_current_user),
    db: AsyncSession = Depends(get_db),
):
    ids = await InventoryService(db).inventory.list_ids(user.id)
    return {"ingredient_ids": sorted(ids)}


@router.get("/suggestions", response_model=list[SuggestionOut])
async def suggestions(
    user: User = Depends(get_current_user),
    db: AsyncSession = Depends(get_db),
) -> list[SuggestionOut]:
    service = InventoryService(db)
    ranked, by_id, _available = await service.suggestions(user)
    recipe_service = RecipeService(db)
    from app.models.ingredient import Ingredient
    from sqlalchemy.orm import selectinload
    from sqlalchemy import select

    result = await db.execute(select(Ingredient).options(selectinload(Ingredient.translations)))
    ingredients = {item.id: item for item in result.scalars().unique().all()}
    out: list[SuggestionOut] = []
    for match in ranked[:20]:
        recipe = by_id[match.recipe_id]
        missing = []
        for ingredient_id in match.missing_ingredient_ids:
            item = ingredients.get(ingredient_id)
            if item is None:
                continue
            missing.append(
                IngredientOut(
                    id=item.id,
                    slug=item.slug,
                    name=getattr(pick_translation(item.translations, user.language), "name", item.slug),
                    emoji=item.emoji,
                    default_unit=item.default_unit,
                )
            )
        out.append(
            SuggestionOut(
                recipe=recipe_service.to_card(recipe, user),
                percentage=match.percentage,
                missing=missing,
            )
        )
    return out
