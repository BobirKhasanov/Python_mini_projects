from decimal import Decimal
from uuid import UUID

from sqlalchemy import select
from sqlalchemy.ext.asyncio import AsyncSession
from sqlalchemy.orm import selectinload

from app.core.exceptions import NotFoundError
from app.models.ingredient import Ingredient
from app.models.user import User
from app.models.user_data import ShoppingList, ShoppingListItem
from app.repositories.recipe_repository import RecipeRepository
from app.repositories.user_data_repository import ShoppingRepository
from app.schemas.common import ShoppingItemOut, ShoppingListOut
from app.services.recipes import pick_translation
from app.services.serving import format_quantity, scale_ingredient
from app.services.shopping import LineItem, aggregate_items


class ShoppingListService:
    def __init__(self, session: AsyncSession) -> None:
        self.session = session
        self.lists = ShoppingRepository(session)
        self.recipes = RecipeRepository(session)

    async def list_all(self, user: User) -> list[ShoppingList]:
        existing = await self.lists.list_for_user(user.id)
        if existing:
            return existing
        created = ShoppingList(user_id=user.id, name="Shopping")
        self.session.add(created)
        await self.session.commit()
        return await self.lists.list_for_user(user.id)

    async def create(self, user: User, name: str) -> ShoppingList:
        row = ShoppingList(user_id=user.id, name=name)
        self.session.add(row)
        await self.session.commit()
        return await self.lists.get(row.id, user.id)  # type: ignore[return-value]

    async def add_recipe(self, user: User, recipe_id: int, servings: int, list_id: UUID | None) -> ShoppingList:
        recipe = await self.recipes.get_by_id(recipe_id)
        if recipe is None:
            raise NotFoundError("RECIPE_NOT_FOUND", "Recipe not found")
        shopping_list = await self._target_list(user, list_id)
        incoming = [
            LineItem(
                ingredient_id=item.ingredient_id,
                quantity=scale_ingredient(
                    Decimal(str(item.quantity)), item.unit, recipe.servings, servings
                ).amount,
                unit=scale_ingredient(Decimal(str(item.quantity)), item.unit, recipe.servings, servings).unit,
            )
            for item in recipe.ingredients
            if not item.optional
        ]
        existing = [
            LineItem(ingredient_id=item.ingredient_id, quantity=Decimal(str(item.quantity)), unit=item.unit)
            for item in shopping_list.items
            if not item.is_completed
        ]
        merged = aggregate_items(existing + incoming)
        for item in list(shopping_list.items):
            if not item.is_completed:
                await self.session.delete(item)
        for row in merged:
            self.session.add(
                ShoppingListItem(
                    shopping_list_id=shopping_list.id,
                    ingredient_id=row.ingredient_id,
                    quantity=row.quantity,
                    unit=row.unit,
                    is_completed=False,
                )
            )
        await self.session.commit()
        return await self.lists.get(shopping_list.id, user.id)  # type: ignore[return-value]

    async def add_item(self, user: User, list_id: UUID, ingredient_id: int, quantity: float, unit: str) -> ShoppingList:
        shopping_list = await self.lists.get(list_id, user.id)
        if shopping_list is None:
            raise NotFoundError("SHOPPING_LIST_NOT_FOUND", "Shopping list not found")
        self.session.add(
            ShoppingListItem(
                shopping_list_id=shopping_list.id,
                ingredient_id=ingredient_id,
                quantity=Decimal(str(quantity)),
                unit=unit,
                is_completed=False,
            )
        )
        await self.session.flush()
        # re-aggregate unchecked items
        return await self.add_recipe_lines(user, shopping_list.id, [])

    async def add_recipe_lines(self, user: User, list_id: UUID, extra: list[LineItem]) -> ShoppingList:
        shopping_list = await self.lists.get(list_id, user.id)
        if shopping_list is None:
            raise NotFoundError("SHOPPING_LIST_NOT_FOUND", "Shopping list not found")
        existing = [
            LineItem(ingredient_id=item.ingredient_id, quantity=Decimal(str(item.quantity)), unit=item.unit)
            for item in shopping_list.items
            if not item.is_completed
        ]
        merged = aggregate_items(existing + extra)
        for item in list(shopping_list.items):
            if not item.is_completed:
                await self.session.delete(item)
        for row in merged:
            self.session.add(
                ShoppingListItem(
                    shopping_list_id=shopping_list.id,
                    ingredient_id=row.ingredient_id,
                    quantity=row.quantity,
                    unit=row.unit,
                    is_completed=False,
                )
            )
        await self.session.commit()
        return await self.lists.get(list_id, user.id)  # type: ignore[return-value]

    async def toggle_item(self, user: User, list_id: UUID, item_id: int, completed: bool) -> ShoppingList:
        shopping_list = await self.lists.get(list_id, user.id)
        if shopping_list is None:
            raise NotFoundError("SHOPPING_LIST_NOT_FOUND", "Shopping list not found")
        item = next((row for row in shopping_list.items if row.id == item_id), None)
        if item is None:
            raise NotFoundError("SHOPPING_ITEM_NOT_FOUND", "Item not found")
        item.is_completed = completed
        await self.session.commit()
        return await self.lists.get(list_id, user.id)  # type: ignore[return-value]

    async def _target_list(self, user: User, list_id: UUID | None) -> ShoppingList:
        if list_id is not None:
            shopping_list = await self.lists.get(list_id, user.id)
            if shopping_list is None:
                raise NotFoundError("SHOPPING_LIST_NOT_FOUND", "Shopping list not found")
            return shopping_list
        lists = await self.list_all(user)
        return lists[0]

    def serialize(self, row: ShoppingList, language: str) -> ShoppingListOut:
        items = []
        for item in row.items:
            name = ""
            emoji = None
            ingredient = item.ingredient
            if ingredient is not None:
                translation = pick_translation(ingredient.translations, language)
                name = getattr(translation, "name", ingredient.slug)
                emoji = ingredient.emoji
            items.append(
                ShoppingItemOut(
                    id=item.id,
                    ingredient_id=item.ingredient_id,
                    name=name or str(item.ingredient_id),
                    emoji=emoji,
                    quantity=format_quantity(item.quantity, item.unit),
                    quantity_value=float(item.quantity),
                    unit=item.unit,
                    is_completed=item.is_completed,
                )
            )
        return ShoppingListOut(id=row.id, name=row.name, items=items)


async def hydrate_list(session: AsyncSession, shopping_list: ShoppingList) -> ShoppingList:
    result = await session.execute(
        select(ShoppingList)
        .options(selectinload(ShoppingList.items).selectinload(ShoppingListItem.ingredient).selectinload(Ingredient.translations))
        .where(ShoppingList.id == shopping_list.id)
    )
    return result.scalar_one()
