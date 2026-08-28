from __future__ import annotations

import hashlib
import hmac
import json
import time
from dataclasses import dataclass
from urllib.parse import parse_qsl

from app.core.exceptions import UnauthorizedError


@dataclass(frozen=True)
class TelegramUser:
    id: int
    first_name: str
    last_name: str | None
    username: str | None
    language_code: str | None


def validate_init_data(
    init_data: str,
    bot_token: str,
    *,
    max_age_seconds: int = 86_400,
    now: int | None = None,
) -> TelegramUser:
    """Validate Telegram Mini App initData. Never trust frontend user fields."""
    if not init_data or not bot_token:
        raise UnauthorizedError("Missing Telegram init data")

    parsed = dict(parse_qsl(init_data, keep_blank_values=True, strict_parsing=False))
    received_hash = parsed.pop("hash", None)
    if not received_hash:
        raise UnauthorizedError("Invalid Telegram init data")

    data_check_string = "\n".join(f"{key}={value}" for key, value in sorted(parsed.items()))
    secret_key = hmac.new(b"WebAppData", bot_token.encode("utf-8"), hashlib.sha256).digest()
    calculated_hash = hmac.new(secret_key, data_check_string.encode("utf-8"), hashlib.sha256).hexdigest()

    if not hmac.compare_digest(calculated_hash, received_hash):
        raise UnauthorizedError("Invalid Telegram init data")

    auth_date_raw = parsed.get("auth_date")
    if not auth_date_raw or not auth_date_raw.isdigit():
        raise UnauthorizedError("Invalid Telegram init data")

    current = now if now is not None else int(time.time())
    if current - int(auth_date_raw) > max_age_seconds:
        raise UnauthorizedError("Telegram init data expired")

    user_raw = parsed.get("user")
    if not user_raw:
        raise UnauthorizedError("Telegram user is missing")

    try:
        payload = json.loads(user_raw)
    except json.JSONDecodeError as exc:
        raise UnauthorizedError("Invalid Telegram user payload") from exc

    user_id = payload.get("id")
    first_name = payload.get("first_name")
    if not isinstance(user_id, int) or not first_name:
        raise UnauthorizedError("Invalid Telegram user payload")

    return TelegramUser(
        id=user_id,
        first_name=str(first_name),
        last_name=str(payload["last_name"]) if payload.get("last_name") else None,
        username=str(payload["username"]) if payload.get("username") else None,
        language_code=str(payload["language_code"]) if payload.get("language_code") else None,
    )


def build_init_data(user: dict[str, object], bot_token: str, auth_date: int) -> str:
    """Test helper: create a valid initData string."""
    user_json = json.dumps(user, separators=(",", ":"), ensure_ascii=False)
    fields = {"auth_date": str(auth_date), "query_id": "test-query", "user": user_json}
    data_check_string = "\n".join(f"{key}={value}" for key, value in sorted(fields.items()))
    secret_key = hmac.new(b"WebAppData", bot_token.encode("utf-8"), hashlib.sha256).digest()
    digest = hmac.new(secret_key, data_check_string.encode("utf-8"), hashlib.sha256).hexdigest()
    from urllib.parse import urlencode

    return urlencode({**fields, "hash": digest})
