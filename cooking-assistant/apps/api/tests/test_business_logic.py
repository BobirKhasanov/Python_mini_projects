from datetime import datetime, timedelta, timezone
from decimal import Decimal

from app.core.telegram_auth import build_init_data, validate_init_data
from app.core.exceptions import UnauthorizedError, ValidationFailedError
from app.services.matching import RecipeIngredientMatch, RecipeMatchInput, match_recipes
from app.services.serving import format_quantity, scale_ingredient, scale_quantity
from app.services.shopping import LineItem, aggregate_items
from app.services.timer import cancel_timer, complete_timer, pause_timer, remaining_ms, resume_timer, start_timer


def test_scale_servings_half() -> None:
    assert scale_quantity(500, 4, 2) == Decimal("250")


def test_scale_servings_up() -> None:
    assert scale_quantity(500, 4, 6) == Decimal("750")


def test_scale_avoids_float_noise() -> None:
    result = scale_ingredient(1, "kg", 4, 2)
    assert format_quantity(result.amount, result.unit) == "0.5 kg"


def test_scale_grams_rounds_for_kitchen() -> None:
    result = scale_ingredient(1000, "g", 6, 5)
    assert format_quantity(result.amount, result.unit) == "833 g"


def test_format_quantity_grams() -> None:
    assert format_quantity(Decimal("250"), "g") == "250 g"
    assert format_quantity(Decimal("1.5"), "tbsp") == "1.5 tbsp"


def test_shopping_aggregation() -> None:
    merged = aggregate_items(
        [
            LineItem(ingredient_id=1, quantity=Decimal("200"), unit="g"),
            LineItem(ingredient_id=1, quantity=Decimal("300"), unit="g"),
        ]
    )
    assert len(merged) == 1
    assert merged[0].quantity == Decimal("500")
    assert merged[0].unit == "g"


def test_shopping_aggregation_mixed_mass_units() -> None:
    merged = aggregate_items(
        [
            LineItem(ingredient_id=7, quantity=Decimal("0.5"), unit="kg"),
            LineItem(ingredient_id=7, quantity=Decimal("250"), unit="g"),
        ]
    )
    assert len(merged) == 1
    assert merged[0].quantity == Decimal("750")
    assert merged[0].unit == "g"


def test_timer_start_pause_resume_complete() -> None:
    now = datetime(2026, 8, 28, 12, 0, tzinfo=timezone.utc)
    running = start_timer(60, now)
    assert remaining_ms(running, now) == 60_000

    paused = pause_timer(running, now + timedelta(seconds=10))
    assert paused.status == "paused"
    assert paused.remaining_ms == 50_000

    resumed = resume_timer(paused, now + timedelta(seconds=20))
    assert resumed.status == "running"
    assert remaining_ms(resumed, now + timedelta(seconds=20)) == 50_000

    done = complete_timer(resumed, now + timedelta(seconds=20))
    assert done.status == "completed"
    assert done.remaining_ms == 0


def test_timer_cancel() -> None:
    now = datetime(2026, 8, 28, 12, 0, tzinfo=timezone.utc)
    cancelled = cancel_timer(start_timer(30, now))
    assert cancelled.status == "cancelled"


def test_timer_rejects_invalid_duration() -> None:
    try:
        start_timer(0)
        assert False
    except ValidationFailedError:
        pass


def test_telegram_valid_init_data() -> None:
    token = "123456:TEST_TOKEN"
    auth_date = 1_700_000_000
    init_data = build_init_data(
        {"id": 42, "first_name": "Bobir", "username": "bobir"},
        token,
        auth_date,
    )
    user = validate_init_data(init_data, token, max_age_seconds=10**12, now=auth_date + 10)
    assert user.id == 42
    assert user.first_name == "Bobir"


def test_telegram_rejects_tampered_hash() -> None:
    token = "123456:TEST_TOKEN"
    init_data = build_init_data({"id": 1, "first_name": "A"}, token, 1_700_000_000)
    tampered = init_data.replace("hash=", "hash=00")
    try:
        validate_init_data(tampered, token, max_age_seconds=10**12, now=1_700_000_000)
        assert False
    except UnauthorizedError:
        pass


def test_telegram_rejects_missing_hash() -> None:
    try:
        validate_init_data("user=%7B%7D&auth_date=1", "token")
        assert False
    except UnauthorizedError:
        pass


def test_recipe_matching_percentage_and_sort() -> None:
    recipes = [
        RecipeMatchInput(
            recipe_id=1,
            popularity_score=1,
            ingredients=[
                RecipeIngredientMatch(1, False),
                RecipeIngredientMatch(2, False),
                RecipeIngredientMatch(3, False),
                RecipeIngredientMatch(4, False),
            ],
        ),
        RecipeMatchInput(
            recipe_id=2,
            popularity_score=50,
            ingredients=[
                RecipeIngredientMatch(1, False),
                RecipeIngredientMatch(2, False),
            ],
        ),
        RecipeMatchInput(
            recipe_id=3,
            popularity_score=99,
            preferred=True,
            ingredients=[
                RecipeIngredientMatch(1, False),
                RecipeIngredientMatch(9, False),
            ],
        ),
    ]
    ranked = match_recipes(recipes, {1, 2, 3})
    assert ranked[0].recipe_id == 2
    assert ranked[0].percentage == 100.0
    assert ranked[1].recipe_id == 1
    assert ranked[1].percentage == 75.0
    assert ranked[2].missing_ingredient_ids == [9]
