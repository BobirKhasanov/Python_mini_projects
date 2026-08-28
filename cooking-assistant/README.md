# Uzbek Cooking Assistant — Telegram Mini App

A personal cooking assistant for Telegram. This is a **standalone product**, not part of savebot.

Primary market: Uzbekistan. Primary cuisine: Uzbek. Architecture is cuisine-agnostic so Turkish, Korean, Italian, and others can be added later without a rewrite.

```
I don't know what to cook
        ↓
Choose / discover a meal
        ↓
See exact ingredients
        ↓
Adjust servings
        ↓
Start cooking
        ↓
Follow instructions
        ↓
Timers + Telegram notifications
        ↓
Meal completed
```

## Stack

| Layer | Tech |
| --- | --- |
| Mini App | React, TypeScript, Vite, Tailwind, TanStack Query, i18next |
| API | FastAPI, Pydantic, SQLAlchemy, Alembic |
| Bot | aiogram 3 |
| Data | PostgreSQL, Redis |
| Auth | Telegram `initData` HMAC validation + JWT |

Never trust `telegram_id` or `admin=true` from the frontend. Admins are resolved from `ADMIN_TELEGRAM_IDS` after initData is verified.

## Layout

```
cooking-assistant/
├── apps/web/       Mini App
├── apps/api/       REST API, worker, seed data
├── apps/bot/       Telegram bot
├── packages/shared
├── migrations/
├── docker-compose.yml
└── .env.example
```

## Local setup

```bash
cd cooking-assistant
cp .env.example .env
# set TELEGRAM_BOT_TOKEN, JWT_SECRET, TELEGRAM_WEBAPP_URL
docker compose up --build
docker compose exec api python -m app.seed.cli
```

Without Docker:

```bash
python3 -m venv .venv
.venv/bin/pip install -r apps/api/requirements.txt
# PostgreSQL + Redis must be running
cd apps/api && PYTHONPATH=. alembic upgrade head
PYTHONPATH=. python -m app.seed.cli
PYTHONPATH=. uvicorn app.main:app --reload

cd apps/web && npm install && npm run dev
cd apps/bot && pip install -r requirements.txt && python main.py
```

Open the Mini App from Telegram, or visit `http://localhost:5173` in a browser. Browser mode uses developer login (`DEV_AUTH_ENABLED`), which is disabled when `APP_ENV=production`.

## Tests

```bash
cd apps/api && PYTHONPATH=. python -m pytest tests -q
cd apps/web && npm test
```

Covered business logic:

- serving calculator (4→2, 4→6, no float noise)
- shopping list aggregation (`200g + 300g = 500g`)
- timer start / pause / resume / complete
- Telegram initData (valid + tampered)
- recipe matching by ingredient availability

## Languages

UI strings go through i18next (`t("recipe.startCooking")`). Recipe names, descriptions, ingredients, and steps are stored as translation rows. Default language is Uzbek; Russian and English ship with the seed data. Users pick a language in Profile.

## Telegram

1. Create a bot with BotFather.
2. Set the Mini App URL (`TELEGRAM_WEBAPP_URL`) to your HTTPS frontend.
3. Put the bot token in `.env`.
4. Optional: `ADMIN_TELEGRAM_IDS=123456789` for the in-app recipe admin.

The bot opens the Mini App on `/start`. A background worker watches cooking timers and sends a Telegram reminder when one finishes — only if the user left timer notifications enabled.

## Seed recipes

Fifteen Uzbek dishes are loaded by the seeder (osh, manti, somsa, lag'mon, sho'rva, dimlama, mastava, qozon kabob, chuchvara, norin, shashlik, dolma, katlama, non, holva). Edit them from the admin API; do not hard-code recipes in React.

## AI

`RecipeAssistant` is an abstraction with a stub provider. The MVP matches recipes from the database ("what can I cook?") instead of generating dishes. A real provider can be added later without coupling the app to one vendor.
