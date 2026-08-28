from datetime import datetime, timezone
from uuid import UUID

from sqlalchemy.ext.asyncio import AsyncSession

from app.core.config import get_settings
from app.core.constants import DEFAULT_LANGUAGE, SUPPORTED_LANGUAGES
from app.core.exceptions import UnauthorizedError, ValidationFailedError
from app.core.security import create_access_token
from app.core.telegram_auth import TelegramUser, validate_init_data
from app.models.user import User
from app.repositories.user_repository import UserRepository


def _normalize_language(code: str | None) -> str:
    if not code:
        return DEFAULT_LANGUAGE
    lowered = code.lower()
    if lowered.startswith("uz"):
        return "uz"
    if lowered.startswith("ru"):
        return "ru"
    if lowered.startswith("en"):
        return "en"
    return DEFAULT_LANGUAGE


class AuthService:
    def __init__(self, session: AsyncSession) -> None:
        self.session = session
        self.users = UserRepository(session)

    async def authenticate_telegram(self, init_data: str) -> tuple[str, User]:
        settings = get_settings()
        telegram_user = validate_init_data(init_data, settings.telegram_bot_token)
        return await self._issue(telegram_user)

    async def authenticate_dev(self, secret: str, first_name: str, language: str) -> tuple[str, User]:
        settings = get_settings()
        if settings.is_production or not settings.dev_auth_enabled:
            raise UnauthorizedError("Developer login is disabled")
        if secret != settings.dev_auth_secret:
            raise UnauthorizedError("Invalid developer secret")
        fake = TelegramUser(
            id=10001,
            first_name=first_name,
            last_name=None,
            username="demo",
            language_code=language,
        )
        return await self._issue(fake)

    async def _issue(self, telegram_user: TelegramUser) -> tuple[str, User]:
        settings = get_settings()
        user = await self.users.get_by_telegram_id(telegram_user.id)
        is_admin = telegram_user.id in settings.admin_id_set
        if user is None:
            user = User(
                telegram_id=telegram_user.id,
                username=telegram_user.username,
                first_name=telegram_user.first_name,
                last_name=telegram_user.last_name,
                language=_normalize_language(telegram_user.language_code),
                is_admin=is_admin,
            )
            await self.users.add(user)
        else:
            user.username = telegram_user.username
            user.first_name = telegram_user.first_name
            user.last_name = telegram_user.last_name
            user.is_admin = is_admin
        user.last_login_at = datetime.now(timezone.utc)
        await self.session.commit()
        await self.session.refresh(user)
        token = create_access_token(user.id, user.telegram_id, user.is_admin)
        return token, user

    async def update_me(self, user: User, **fields: object) -> User:
        language = fields.get("language")
        if language is not None:
            if language not in SUPPORTED_LANGUAGES:
                raise ValidationFailedError("Unsupported language")
            user.language = str(language)
        for key in (
            "notifications_enabled",
            "timer_notifications",
            "meal_plan_reminders",
            "shopping_reminders",
        ):
            if key in fields and fields[key] is not None:
                setattr(user, key, fields[key])
        await self.session.commit()
        await self.session.refresh(user)
        return user
