from __future__ import annotations

import asyncio
from datetime import datetime, timezone

import httpx

from app.core.config import get_settings
from app.core.database import SessionLocal
from app.core.logging import configure_logging, get_logger
from app.models.recipe import Recipe, RecipeStep, RecipeStepTranslation
from app.repositories.user_data_repository import CookingRepository
from app.services import timer as timer_logic
from app.services.timer import TimerState

configure_logging()
logger = get_logger("timer_worker")


MESSAGES = {
    "uz": {
        "title": "⏰ Oshpazlik vaqti!",
        "body": "Tekshirish vaqti keldi.\n\n{recipe}\n{step}-qadam — {name}",
    },
    "ru": {
        "title": "⏰ Время на кухне!",
        "body": "Пора проверить блюдо.\n\n{recipe}\nШаг {step} — {name}",
    },
    "en": {
        "title": "⏰ Cooking time!",
        "body": "Time to check your dish.\n\n{recipe}\nStep {step} — {name}",
    },
}


async def _send_telegram(chat_id: int, text: str, bot_token: str) -> None:
    url = f"https://api.telegram.org/bot{bot_token}/sendMessage"
    async with httpx.AsyncClient(timeout=15) as client:
        response = await client.post(url, json={"chat_id": chat_id, "text": text})
        if response.status_code >= 400:
            logger.error("telegram_notify_failed", status=response.status_code, chat_id=chat_id)


async def tick() -> int:
    settings = get_settings()
    now = datetime.now(timezone.utc)
    notified = 0
    async with SessionLocal() as session:
        cooking = CookingRepository(session)
        due = await cooking.due_timers(now)
        for timer in due:
            state = TimerState(
                status=timer.status,
                duration_seconds=timer.duration_seconds,
                remaining_ms=timer.remaining_ms,
                ends_at=timer.ends_at,
                notified=timer.notified,
            )
            if not timer_logic.should_notify(state, now):
                continue
            timer.status = "completed"
            timer.remaining_ms = 0
            timer.notified = True
            user = timer.session.user
            if (
                user
                and user.notifications_enabled
                and user.timer_notifications
                and settings.telegram_bot_token
            ):
                language = user.language if user.language in MESSAGES else "uz"
                template = MESSAGES[language]
                recipe_name = timer.session.recipe.slug if timer.session.recipe else ""
                step_number = 0
                if timer.step_id:
                    step = await session.get(RecipeStep, timer.step_id)
                    step_number = step.step_number if step else 0
                text = f"{template['title']}\n\n" + template["body"].format(
                    recipe=recipe_name,
                    step=step_number or "—",
                    name=timer.name,
                )
                try:
                    await _send_telegram(user.telegram_id, text, settings.telegram_bot_token)
                except Exception:
                    logger.exception("telegram_notify_exception", timer_id=str(timer.id))
            notified += 1
            logger.info("timer_completed", timer_id=str(timer.id), session_id=str(timer.session_id))
        await session.commit()
    return notified


async def run_forever() -> None:
    logger.info("timer_worker_started")
    while True:
        try:
            await tick()
        except Exception:
            logger.exception("timer_worker_tick_failed")
        await asyncio.sleep(2)


if __name__ == "__main__":
    asyncio.run(run_forever())
