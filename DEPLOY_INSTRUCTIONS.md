# Инструкция по деплою на GitHub

## Проблема
Диск заполнен на 100%, поэтому git не может индексировать файлы. Необходимо освободить место на диске перед деплоем.

## Решение 1: Освободить место и использовать git

1. Освободите место на диске (удалите ненужные файлы, очистите корзину, удалите старые Docker образы)
2. После освобождения места выполните:

```bash
cd /Users/bobir/Desktop/bot

# Добавить все файлы проекта
git add cmd/ internal/ docker-compose.yaml docker-compose.dev.yaml Dockerfile Dockerfile.dev go.mod go.sum sqlc.yaml LICENSE CONTRIBUTING.md DOCKER_GUIDE.md README.md SETUP.md .gitignore

# Удалить старые Python файлы
git rm -r app/ *.py *.sh *.txt Procfile nixpacks.toml railway.json render.yaml runtime.txt 2>/dev/null || true
git rm *.md 2>/dev/null || true  # Удалить старые MD файлы кроме README.md, SETUP.md, CONTRIBUTING.md, DOCKER_GUIDE.md

# Закоммитить изменения
git commit -m "Migrate to Go bot with Uzbek language support

- Replaced Python bot with Go implementation
- Added Uzbek language support
- Custom welcome message
- Fixed caption for all media: '📥 @savefasterbot orqali yuklab olindi.'
- Removed settings, extractors, and GitHub buttons
- Updated Docker configuration"

# Отправить на GitHub
git push origin main
```

## Решение 2: Использовать GitHub Web Interface

Если не можете освободить место, можно загрузить файлы через веб-интерфейс GitHub:

1. Перейдите на https://github.com/BobirKhasanov/savefasterbot
2. Нажмите "Add file" → "Upload files"
3. Загрузите следующие файлы и папки:
   - `cmd/` (вся папка)
   - `internal/` (вся папка)
   - `docker-compose.yaml`
   - `docker-compose.dev.yaml`
   - `Dockerfile`
   - `Dockerfile.dev`
   - `go.mod`
   - `go.sum`
   - `sqlc.yaml`
   - `LICENSE`
   - `CONTRIBUTING.md`
   - `DOCKER_GUIDE.md`
   - `README.md`
   - `SETUP.md`
   - `.gitignore`

4. Удалите старые Python файлы через веб-интерфейс

## Файлы для загрузки

### Обязательные файлы:
- `cmd/main.go` - точка входа
- `internal/` - весь код бота
- `go.mod`, `go.sum` - зависимости Go
- `docker-compose.yaml`, `Dockerfile` - Docker конфигурация
- `sqlc.yaml` - конфигурация SQLC

### Документация:
- `README.md`
- `SETUP.md`
- `CONTRIBUTING.md`
- `DOCKER_GUIDE.md`
- `LICENSE`

### Конфигурация:
- `.gitignore`
- `private/.gitignore` (уже существует)

## Важно

⚠️ **НЕ загружайте** следующие файлы:
- `.env` - содержит секретные ключи
- `logs/` - логи
- `downloads/` - загруженные файлы
- `private/config.yaml` - конфигурация с секретами
- `private/cookies/` - куки

Эти файлы уже добавлены в `.gitignore`.



