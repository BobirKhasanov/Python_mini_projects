from __future__ import annotations

from dataclasses import dataclass, field


@dataclass(frozen=True)
class RecipeIngredientMatch:
    ingredient_id: int
    optional: bool


@dataclass(frozen=True)
class RecipeMatchInput:
    recipe_id: int
    popularity_score: int
    ingredients: list[RecipeIngredientMatch]
    preferred: bool = False


@dataclass(frozen=True)
class RecipeMatchResult:
    recipe_id: int
    percentage: float
    matched_count: int
    required_count: int
    missing_ingredient_ids: list[int]
    popularity_score: int
    preferred: bool


def match_recipes(
    recipes: list[RecipeMatchInput],
    available_ingredient_ids: set[int],
) -> list[RecipeMatchResult]:
    results: list[RecipeMatchResult] = []
    available = set(available_ingredient_ids)

    for recipe in recipes:
        required = [item.ingredient_id for item in recipe.ingredients if not item.optional]
        if not required:
            continue
        missing = [ingredient_id for ingredient_id in required if ingredient_id not in available]
        matched = len(required) - len(missing)
        percentage = round((matched / len(required)) * 100, 1)
        results.append(
            RecipeMatchResult(
                recipe_id=recipe.recipe_id,
                percentage=percentage,
                matched_count=matched,
                required_count=len(required),
                missing_ingredient_ids=missing,
                popularity_score=recipe.popularity_score,
                preferred=recipe.preferred,
            )
        )

    results.sort(
        key=lambda item: (-item.percentage, -int(item.preferred), -item.popularity_score, item.recipe_id)
    )
    return results
