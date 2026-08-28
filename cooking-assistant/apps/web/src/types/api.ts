export type User = {
  id: string;
  telegram_id: number;
  username: string | null;
  first_name: string | null;
  last_name: string | null;
  language: "uz" | "ru" | "en";
  is_admin: boolean;
  notifications_enabled: boolean;
  timer_notifications: boolean;
  meal_plan_reminders: boolean;
  shopping_reminders: boolean;
};

export type RecipeCard = {
  id: number;
  slug: string;
  name: string;
  cuisine: string;
  cuisine_slug: string;
  difficulty: string;
  total_time_minutes: number;
  servings: number;
  image_url: string | null;
  is_favorite: boolean;
  tags: string[];
};

export type IngredientAmount = {
  ingredient_id: number;
  slug: string;
  name: string;
  emoji: string | null;
  quantity: string;
  quantity_value: number;
  unit: string;
  optional: boolean;
  sort_order: number;
};

export type RecipeStep = {
  id: number;
  step_number: number;
  title: string;
  description: string;
  duration_seconds: number | null;
  timer_required: boolean;
  image_url: string | null;
};

export type RecipeDetail = RecipeCard & {
  description: string;
  prep_time_minutes: number;
  cook_time_minutes: number;
  ingredients: IngredientAmount[];
  steps: RecipeStep[];
};

export type Timer = {
  id: string;
  name: string;
  status: string;
  duration_seconds: number;
  remaining_ms: number;
  ends_at: string | null;
  step_id: number | null;
};

export type CookingSession = {
  id: string;
  recipe_id: number;
  recipe_slug: string;
  servings: number;
  current_step: number;
  total_steps: number;
  status: string;
  timers: Timer[];
};

export type ShoppingItem = {
  id: number;
  ingredient_id: number;
  name: string;
  emoji: string | null;
  quantity: string;
  quantity_value: number;
  unit: string;
  is_completed: boolean;
};

export type ShoppingList = {
  id: string;
  name: string;
  items: ShoppingItem[];
};

export type Ingredient = {
  id: number;
  slug: string;
  name: string;
  emoji: string | null;
  default_unit: string;
};

export type Suggestion = {
  recipe: RecipeCard;
  percentage: number;
  missing: Ingredient[];
};

export type MealPlan = {
  id: number;
  date: string;
  meal_type: string;
  recipe: RecipeCard | null;
};

export type ApiError = {
  error: { code: string; message: string };
};
