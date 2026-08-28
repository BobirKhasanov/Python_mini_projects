from aiogram import Router
from aiogram.filters import CommandStart
from aiogram.types import Message

from keyboards.app import open_app_keyboard
from services.config import settings

router = Router()

WELCOME = {
    "uz": (
        "Salom, {name}! 👩‍🍳\n\n"
        "Men sizning oshpazlik yordamchingizman.\n"
        "Bugun nima pishiramiz?",
        "🍲 Mini ilovani ochish",
    ),
    "ru": (
        "Привет, {name}! 👩‍🍳\n\n"
        "Я ваш кулинарный помощник.\n"
        "Что приготовим сегодня?",
        "🍲 Открыть приложение",
    ),
    "en": (
        "Hello, {name}! 👩‍🍳\n\n"
        "I am your cooking assistant.\n"
        "What shall we cook today?",
        "🍲 Open the Mini App",
    ),
}


@router.message(CommandStart())
async def start(message: Message) -> None:
    language = (message.from_user.language_code or "uz")[:2]
    if language not in WELCOME:
        language = "uz"
    text, button = WELCOME[language]
    name = message.from_user.first_name or ""
    await message.answer(
        text.format(name=name),
        reply_markup=open_app_keyboard(settings.telegram_webapp_url, button),
    )
