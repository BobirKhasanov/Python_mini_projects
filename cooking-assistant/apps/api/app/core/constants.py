from enum import StrEnum

SUPPORTED_LANGUAGES: tuple[str, ...] = ("uz", "ru", "en")
DEFAULT_LANGUAGE = "uz"

MASS_UNITS: tuple[str, ...] = ("g", "kg")
VOLUME_UNITS: tuple[str, ...] = ("ml", "l", "tsp", "tbsp", "cup")
COUNT_UNITS: tuple[str, ...] = ("pcs", "piece", "clove")
SUPPORTED_UNITS: tuple[str, ...] = MASS_UNITS + VOLUME_UNITS + COUNT_UNITS


class Difficulty(StrEnum):
    EASY = "easy"
    MEDIUM = "medium"
    HARD = "hard"


class MealType(StrEnum):
    BREAKFAST = "breakfast"
    LUNCH = "lunch"
    DINNER = "dinner"
    DESSERT = "dessert"


class CookingSessionStatus(StrEnum):
    IN_PROGRESS = "in_progress"
    PAUSED = "paused"
    COMPLETED = "completed"
    ABANDONED = "abandoned"


class TimerStatus(StrEnum):
    IDLE = "idle"
    RUNNING = "running"
    PAUSED = "paused"
    COMPLETED = "completed"
    CANCELLED = "cancelled"


class TagSlug(StrEnum):
    QUICK = "quick"
    MEAT = "meat"
    HEALTHY = "healthy"
    BUDGET = "budget"
    POPULAR = "popular"
    VEGETARIAN = "vegetarian"
    BREAKFAST = "breakfast"
    LUNCH = "lunch"
    DINNER = "dinner"
    DESSERT = "dessert"
