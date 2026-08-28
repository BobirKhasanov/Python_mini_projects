from __future__ import annotations

from dataclasses import dataclass
from datetime import datetime, timezone

from app.core.constants import TimerStatus
from app.core.exceptions import ValidationFailedError


@dataclass
class TimerState:
    status: str
    duration_seconds: int
    remaining_ms: int
    ends_at: datetime | None
    notified: bool = False


def _now(moment: datetime | None) -> datetime:
    current = moment or datetime.now(timezone.utc)
    if current.tzinfo is None:
        return current.replace(tzinfo=timezone.utc)
    return current


def remaining_ms(state: TimerState, moment: datetime | None = None) -> int:
    if state.status == TimerStatus.RUNNING and state.ends_at is not None:
        delta = int((state.ends_at - _now(moment)).total_seconds() * 1000)
        return max(0, delta)
    return max(0, state.remaining_ms)


def start_timer(duration_seconds: int, moment: datetime | None = None) -> TimerState:
    if duration_seconds <= 0:
        raise ValidationFailedError("Timer duration must be positive")
    current = _now(moment)
    remaining = duration_seconds * 1000
    return TimerState(
        status=TimerStatus.RUNNING,
        duration_seconds=duration_seconds,
        remaining_ms=remaining,
        ends_at=datetime.fromtimestamp(current.timestamp() + duration_seconds, tz=timezone.utc),
        notified=False,
    )


def pause_timer(state: TimerState, moment: datetime | None = None) -> TimerState:
    if state.status != TimerStatus.RUNNING:
        raise ValidationFailedError("Only a running timer can be paused")
    left = remaining_ms(state, moment)
    return TimerState(
        status=TimerStatus.PAUSED,
        duration_seconds=state.duration_seconds,
        remaining_ms=left,
        ends_at=None,
        notified=False,
    )


def resume_timer(state: TimerState, moment: datetime | None = None) -> TimerState:
    if state.status != TimerStatus.PAUSED:
        raise ValidationFailedError("Only a paused timer can be resumed")
    current = _now(moment)
    seconds = state.remaining_ms / 1000
    return TimerState(
        status=TimerStatus.RUNNING,
        duration_seconds=state.duration_seconds,
        remaining_ms=state.remaining_ms,
        ends_at=datetime.fromtimestamp(current.timestamp() + seconds, tz=timezone.utc),
        notified=False,
    )


def cancel_timer(state: TimerState) -> TimerState:
    if state.status in {TimerStatus.COMPLETED, TimerStatus.CANCELLED}:
        raise ValidationFailedError("Timer is already finished")
    return TimerState(
        status=TimerStatus.CANCELLED,
        duration_seconds=state.duration_seconds,
        remaining_ms=0,
        ends_at=None,
        notified=state.notified,
    )


def complete_timer(state: TimerState, moment: datetime | None = None) -> TimerState:
    if state.status == TimerStatus.CANCELLED:
        raise ValidationFailedError("Cancelled timer cannot be completed")
    if remaining_ms(state, moment) > 0 and state.status == TimerStatus.RUNNING:
        # Completing early is allowed — the cook decided the step is done.
        pass
    return TimerState(
        status=TimerStatus.COMPLETED,
        duration_seconds=state.duration_seconds,
        remaining_ms=0,
        ends_at=None,
        notified=state.notified,
    )


def should_notify(state: TimerState, moment: datetime | None = None) -> bool:
    if state.status != TimerStatus.RUNNING or state.notified:
        return False
    return remaining_ms(state, moment) == 0
