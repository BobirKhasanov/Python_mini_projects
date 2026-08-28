from __future__ import annotations

from collections import defaultdict
from dataclasses import dataclass
from decimal import Decimal

from app.services.serving import Quantity, add_quantities, can_aggregate, from_base, to_base


@dataclass(frozen=True)
class LineItem:
    ingredient_id: int
    quantity: Decimal
    unit: str


@dataclass(frozen=True)
class AggregatedItem:
    ingredient_id: int
    quantity: Decimal
    unit: str


def aggregate_items(items: list[LineItem]) -> list[AggregatedItem]:
    grouped: dict[tuple[int, str], list[LineItem]] = defaultdict(list)
    leftovers: list[LineItem] = []

    for item in items:
        try:
            _, base_kind = to_base(item.quantity, item.unit)
            grouped[(item.ingredient_id, base_kind)].append(item)
        except ValueError:
            leftovers.append(item)

    aggregated: list[AggregatedItem] = []
    for (ingredient_id, base_kind), group in grouped.items():
        total_base = Decimal("0")
        preferred_unit = group[0].unit
        same_unit = all(entry.unit.lower() == preferred_unit.lower() for entry in group)
        for entry in group:
            total_base += to_base(entry.quantity, entry.unit)[0]
        result = from_base(total_base, base_kind, preferred_unit=preferred_unit if same_unit else None)
        aggregated.append(
            AggregatedItem(ingredient_id=ingredient_id, quantity=result.amount, unit=result.unit)
        )

    for item in leftovers:
        aggregated.append(AggregatedItem(ingredient_id=item.ingredient_id, quantity=item.quantity, unit=item.unit))

    aggregated.sort(key=lambda row: (row.ingredient_id, row.unit))
    return aggregated


def merge_two(item_a: LineItem, item_b: LineItem) -> AggregatedItem | None:
    if item_a.ingredient_id != item_b.ingredient_id:
        return None
    if not can_aggregate(item_a.unit, item_b.unit):
        return None
    combined = add_quantities(item_a.quantity, item_a.unit, item_b.quantity, item_b.unit)
    return AggregatedItem(ingredient_id=item_a.ingredient_id, quantity=combined.amount, unit=combined.unit)
