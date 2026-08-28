.PHONY: help up down logs migrate seed test test-api test-web lint install

help:
	@echo "Uzbek Cooking Assistant"
	@echo ""
	@echo "  make install   Install API and web dependencies locally"
	@echo "  make up        Start the stack with Docker Compose"
	@echo "  make down      Stop the stack"
	@echo "  make logs      Follow container logs"
	@echo "  make migrate   Run database migrations"
	@echo "  make seed      Load Uzbek recipe seed data"
	@echo "  make test      Run API and web tests"
	@echo "  make test-api  Run API tests"
	@echo "  make test-web  Run frontend tests"

install:
	python3 -m venv .venv
	.venv/bin/pip install -r apps/api/requirements.txt
	cd apps/web && npm install

up:
	docker compose up --build

down:
	docker compose down

logs:
	docker compose logs -f

migrate:
	cd apps/api && alembic -c /app/alembic.ini upgrade head || \
		cd apps/api && PYTHONPATH=. alembic upgrade head

seed:
	docker compose exec api python -m app.seed.cli || \
		cd apps/api && PYTHONPATH=. python -m app.seed.cli

test: test-api test-web

test-api:
	cd apps/api && PYTHONPATH=. python -m pytest tests -q

test-web:
	cd apps/web && npm test
