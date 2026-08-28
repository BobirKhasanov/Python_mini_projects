from __future__ import annotations

from abc import ABC, abstractmethod
from dataclasses import dataclass


@dataclass(frozen=True)
class Suggestion:
    title: str
    recipe_slug: str | None
    reason: str


class RecipeAssistant(ABC):
    """Provider-agnostic cooking assistant. MVP uses a database-backed stub."""

    @abstractmethod
    async def suggest_recipes(self, ingredient_names: list[str], language: str) -> list[Suggestion]:
        raise NotImplementedError

    @abstractmethod
    async def generate_recipe(self, prompt: str, language: str) -> Suggestion:
        raise NotImplementedError

    @abstractmethod
    async def substitute_ingredient(self, ingredient: str, recipe_slug: str, language: str) -> str:
        raise NotImplementedError


class StubRecipeAssistant(RecipeAssistant):
    async def suggest_recipes(self, ingredient_names: list[str], language: str) -> list[Suggestion]:
        return []

    async def generate_recipe(self, prompt: str, language: str) -> Suggestion:
        return Suggestion(
            title="",
            recipe_slug=None,
            reason="AI generation is not enabled in the MVP. Use the recipe database instead.",
        )

    async def substitute_ingredient(self, ingredient: str, recipe_slug: str, language: str) -> str:
        return ""


def get_recipe_assistant() -> RecipeAssistant:
    return StubRecipeAssistant()
