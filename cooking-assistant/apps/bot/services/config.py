from pydantic_settings import BaseSettings, SettingsConfigDict


class Settings(BaseSettings):
    model_config = SettingsConfigDict(env_file=(".env", "../../.env"), extra="ignore")

    telegram_bot_token: str = ""
    telegram_webapp_url: str = "http://localhost:5173"
    api_base_url: str = "http://localhost:8000"


settings = Settings()
