from aiogram.types import InlineKeyboardMarkup, MenuButtonWebApp, WebAppInfo
from aiogram.utils.keyboard import InlineKeyboardBuilder


def open_app_keyboard(url: str, label: str) -> InlineKeyboardMarkup:
    builder = InlineKeyboardBuilder()
    builder.button(text=label, web_app=WebAppInfo(url=url))
    return builder.as_markup()


def menu_button(url: str, label: str) -> MenuButtonWebApp:
    return MenuButtonWebApp(text=label, web_app=WebAppInfo(url=url))
