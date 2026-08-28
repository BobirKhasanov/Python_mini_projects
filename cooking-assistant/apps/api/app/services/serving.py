from __future__ import annotations

from dataclasses import dataclass
from decimal import Decimal, ROUND_HALF_UP

from app.core.constants import SUPPORTED_UNITS

TWOPLACES = Decimal("0.01")
THREEPLACES = Decimal("0.001")

_TO_BASE: dict[str, tuple[str, Decimal]] = {
    "g": ("g", Decimal("1")),
    "kg": ("g", Decimal("1000")),
    "ml": ("ml", Decimal("1")),
    "l": ("ml", Decimal("1000")),
    "tsp": ("ml", Decimal("5")),
    "tbsp": ("ml", Decimal("15")),
    "cup": ("ml", Decimal("240")),
    "pcs": ("pcs", Decimal("1")),
    "piece": ("pcs", Decimal("1")),
    "clove": ("clove", Decimal("1")),
}


@dataclass(frozen=True)
class Quantity:
    amount: Decimal
    unit: str

    def formatted(self) -> str:
        return format_quantity(self.amount, self.unit)


def _as_decimal(value: Decimal | int | float | str) -> Decimal:
    return Decimal(str(value))


def scale_quantity(
    quantity: Decimal | int | float | str,
    from_servings: int,
    to_servings: int,
) -> Decimal:
    if from_servings <= 0 or to_servings <= 0:
        raise ValueError("Servings must be positive")
    amount = _as_decimal(quantity)
    factor = Decimal(to_servings) / Decimal(from_servings)
    scaled = (amount * factor).quantize(THREEPLACES, rounding=ROUND_HALF_UP)
    return _trim(scaled)


def to_base(amount: Decimal | int | float | str, unit: str) -> tuple[Decimal, str]:
    unit_key = unit.lower()
    if unit_key not in _TO_BASE:
        raise ValueError(f"Unsupported unit: {unit}")
    base_unit, multiplier = _TO_BASE[unit_key]
    return _as_decimal(amount) * multiplier, base_unit


def from_base(amount: Decimal, base_unit: str, preferred_unit: str | None = None) -> Quantity:
    if preferred_unit:
        preferred = preferred_unit.lower()
        if preferred in _TO_BASE and _TO_BASE[preferred][0] == base_unit:
            multiplier = _TO_BASE[preferred][1]
            converted = (amount / multiplier).quantize(THREEPLACES, rounding=ROUND_HALF_UP)
            return Quantity(_trim(converted), preferred)

    if base_unit == "g" and amount >= Decimal("1000"):
        kilos = (amount / Decimal("1000")).quantize(THREEPLACES, rounding=ROUND_HALF_UP)
        return Quantity(_trim(kilos), "kg")
    if base_unit == "ml" and amount >= Decimal("1000"):
        liters = (amount / Decimal("1000")).quantize(THREEPLACES, rounding=ROUND_HALF_UP)
        return Quantity(_trim(liters), "l")
    return Quantity(_trim(amount.quantize(THREEPLACES, rounding=ROUND_HALF_UP)), base_unit)


def format_quantity(amount: Decimal | int | float | str, unit: str) -> str:
    value = _trim(_as_decimal(amount).quantize(THREEPLACES, rounding=ROUND_HALF_UP))
    text = format(value, "f")
    if "." in text:
        text = text.rstrip("0").rstrip(".")
    return f"{text} {unit}"


def can_aggregate(unit_a: str, unit_b: str) -> bool:
    try:
        return to_base(1, unit_a)[1] == to_base(1, unit_b)[1]
    except ValueError:
        return unit_a.lower() == unit_b.lower()


def add_quantities(amount_a: Decimal, unit_a: str, amount_b: Decimal, unit_b: str) -> Quantity:
    base_a, kind_a = to_base(amount_a, unit_a)
    base_b, kind_b = to_base(amount_b, unit_b)
    if kind_a != kind_b:
        raise ValueError("Cannot add incompatible units")
    preferred = unit_a if unit_a.lower() == unit_b.lower() else None
    return from_base(base_a + base_b, kind_a, preferred_unit=preferred)


def scale_ingredient(
    quantity: Decimal | int | float | str,
    unit: str,
    from_servings: int,
    to_servings: int,
) -> Quantity:
    if unit.lower() not in SUPPORTED_UNITS:
        raise ValueError(f"Unsupported unit: {unit}")
    scaled = scale_quantity(quantity, from_servings, to_servings)
    result = from_base(*to_base(scaled, unit), preferred_unit=unit)
    return Quantity(_kitchen_round(result.amount, result.unit), result.unit)


def _kitchen_round(amount: Decimal, unit: str) -> Decimal:
    unit_key = unit.lower()
    if unit_key in {"g", "ml"} and amount >= Decimal("10"):
        return amount.quantize(Decimal("1"), rounding=ROUND_HALF_UP)
    if unit_key in {"pcs", "piece", "clove"} and amount >= 1:
        whole = amount.quantize(Decimal("1"), rounding=ROUND_HALF_UP)
        if abs(amount - whole) < Decimal("0.05"):
            return whole
    return _trim(amount)


def _trim(value: Decimal) -> Decimal:
    normalized = value.quantize(THREEPLACES, rounding=ROUND_HALF_UP)
    if normalized == normalized.to_integral():
        return normalized.to_integral()
    as_two = normalized.quantize(TWOPLACES, rounding=ROUND_HALF_UP)
    if as_two == normalized:
        return as_two
    return normalized
