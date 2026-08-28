from datetime import datetime
from uuid import UUID

from pydantic import BaseModel, ConfigDict, Field


class ORMModel(BaseModel):
    model_config = ConfigDict(from_attributes=True)


class TelegramAuthRequest(BaseModel):
    init_data: str = Field(min_length=10)


class DevAuthRequest(BaseModel):
    secret: str
    first_name: str = "Bobir"
    language: str = "uz"


class NotificationPrefs(BaseModel):
    notifications_enabled: bool
    timer_notifications: bool
    meal_plan_reminders: bool
    shopping_reminders: bool


class UpdateMeRequest(BaseModel):
    language: str | None = None
    notifications_enabled: bool | None = None
    timer_notifications: bool | None = None
    meal_plan_reminders: bool | None = None
    shopping_reminders: bool | None = None


class UserOut(ORMModel):
    id: UUID
    telegram_id: int
    username: str | None
    first_name: str | None
    last_name: str | None
    language: str
    is_admin: bool
    notifications_enabled: bool
    timer_notifications: bool
    meal_plan_reminders: bool
    shopping_reminders: bool


class AuthResponse(BaseModel):
    access_token: str
    token_type: str = "bearer"
    user: UserOut


class TranslatedName(BaseModel):
    language: str
    name: str
    description: str | None = None


class IngredientAmountOut(BaseModel):
    ingredient_id: int
    slug: str
    name: str
    emoji: str | None
    quantity: str
    quantity_value: float
    unit: str
    optional: bool
    sort_order: int


class RecipeStepOut(BaseModel):
    id: int
    step_number: int
    title: str
    description: str
    duration_seconds: int | None
    timer_required: bool
    image_url: str | None


class RecipeCardOut(BaseModel):
    id: int
    slug: str
    name: str
    cuisine: str
    cuisine_slug: str
    difficulty: str
    total_time_minutes: int
    servings: int
    image_url: str | None
    is_favorite: bool
    tags: list[str]


class RecipeDetailOut(RecipeCardOut):
    description: str
    prep_time_minutes: int
    cook_time_minutes: int
    ingredients: list[IngredientAmountOut]
    steps: list[RecipeStepOut]


class RecipeListOut(BaseModel):
    items: list[RecipeCardOut]
    total: int
    limit: int
    offset: int


class FavoriteToggleOut(BaseModel):
    is_favorite: bool


class CookingSessionCreate(BaseModel):
    recipe_id: int
    servings: int = Field(ge=1, le=24)


class TimerOut(BaseModel):
    id: UUID
    name: str
    status: str
    duration_seconds: int
    remaining_ms: int
    ends_at: datetime | None
    step_id: int | None


class CookingSessionOut(BaseModel):
    id: UUID
    recipe_id: int
    recipe_slug: str
    servings: int
    current_step: int
    total_steps: int
    status: str
    timers: list[TimerOut]


class TimerCreate(BaseModel):
    step_id: int | None = None
    name: str | None = None
    duration_seconds: int | None = Field(default=None, ge=1, le=24 * 3600)


class ShoppingListCreate(BaseModel):
    name: str = Field(min_length=1, max_length=128)


class ShoppingItemCreate(BaseModel):
    ingredient_id: int
    quantity: float = Field(gt=0)
    unit: str


class ShoppingItemOut(BaseModel):
    id: int
    ingredient_id: int
    name: str
    emoji: str | None
    quantity: str
    quantity_value: float
    unit: str
    is_completed: bool


class ShoppingListOut(BaseModel):
    id: UUID
    name: str
    items: list[ShoppingItemOut]


class AddRecipeToListRequest(BaseModel):
    recipe_id: int
    servings: int = Field(ge=1, le=24)
    shopping_list_id: UUID | None = None


class MealPlanUpsert(BaseModel):
    date: str
    meal_type: str
    recipe_id: int | None = None


class MealPlanOut(BaseModel):
    id: int
    date: str
    meal_type: str
    recipe: RecipeCardOut | None


class InventoryUpdate(BaseModel):
    ingredient_ids: list[int]


class IngredientOut(BaseModel):
    id: int
    slug: str
    name: str
    emoji: str | None
    default_unit: str


class SuggestionOut(BaseModel):
    recipe: RecipeCardOut
    percentage: float
    missing: list[IngredientOut]


class AdminRecipeCreate(BaseModel):
    slug: str
    cuisine_slug: str
    difficulty: str
    prep_time_minutes: int
    cook_time_minutes: int
    servings: int
    image_url: str | None = None
    is_published: bool = False
    tags: list[str] = []
    translations: dict[str, dict[str, str]]
