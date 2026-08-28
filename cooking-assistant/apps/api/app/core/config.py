from functools import lru_cache

from pydantic import Field
from pydantic_settings import BaseSettings, SettingsConfigDict


class Settings(BaseSettings):
    model_config = SettingsConfigDict(
        env_file=(".env", "../../.env"),
        env_file_encoding="utf-8",
        extra="ignore",
    )

    app_env: str = "development"
    app_name: str = "Uzbek Cooking Assistant"
    api_host: str = "0.0.0.0"
    api_port: int = 8000
    log_level: str = "INFO"

    database_url: str = "postgresql+asyncpg://cooking:cooking@localhost:5432/cooking"
    database_url_sync: str = "postgresql://cooking:cooking@localhost:5432/cooking"
    redis_url: str = "redis://localhost:6379/0"

    jwt_secret: str = "change-me-to-a-long-random-string"
    jwt_algorithm: str = "HS256"
    jwt_expire_minutes: int = 60 * 24 * 7
    dev_auth_enabled: bool = True
    dev_auth_secret: str = "dev-only-change-me"

    telegram_bot_token: str = ""
    telegram_webapp_url: str = "http://localhost:5173"
    telegram_bot_username: str = ""
    admin_telegram_ids: str = ""

    cors_origins: str = "http://localhost:5173,https://web.telegram.org"

    ai_api_key: str = ""
    ai_provider: str = "stub"

    rate_limit_per_minute: int = 120

    @property
    def is_production(self) -> bool:
        return self.app_env.lower() == "production"

    @property
    def cors_origin_list(self) -> list[str]:
        return [item.strip() for item in self.cors_origins.split(",") if item.strip()]

    @property
    def admin_id_set(self) -> set[int]:
        values: set[int] = set()
        for raw in self.admin_telegram_ids.split(","):
            raw = raw.strip()
            if raw.isdigit():
                values.add(int(raw))
        return values


@lru_cache
def get_settings() -> Settings:
    return Settings()
