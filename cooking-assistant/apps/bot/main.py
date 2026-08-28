import asyncio
import logging

from aiogram import Bot, Dispatcher
from aiogram.client.default import DefaultBotProperties
from aiogram.enums import ParseMode

from handlers.start import router
from keyboards.app import menu_button
from services.config import settings

logging.basicConfig(level=logging.INFO)


async def main() -> None:
    if not settings.telegram_bot_token:
        raise RuntimeError("TELEGRAM_BOT_TOKEN is required")
    bot = Bot(settings.telegram_bot_token, default=DefaultBotProperties(parse_mode=ParseMode.HTML))
    dp = Dispatcher()
    dp.include_router(router)
    await bot.set_chat_menu_button(menu_button=menu_button(settings.telegram_webapp_url, "🍲 Cook"))
    await dp.start_polling(bot)


if __name__ == "__main__":
    asyncio.run(main())
