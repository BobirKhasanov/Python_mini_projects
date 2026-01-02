# 📤 Пошаговая инструкция: Загрузка через GitHub Web Interface

## Шаг 1: Откройте репозиторий
1. Перейдите на: https://github.com/BobirKhasanov/savebot
2. Если репозиторий пустой, вы увидите страницу с кнопкой "uploading an existing file"

## Шаг 2: Начните загрузку
1. Нажмите кнопку **"Add file"** (в правом верхнем углу)
2. Выберите **"Upload files"**

## Шаг 3: Загрузите файлы

### Вариант A: Перетащите папки и файлы
1. Откройте Finder
2. Перейдите в `/Users/bobir/Desktop/bot`
3. Перетащите следующие папки и файлы в окно браузера:

**Папки (перетащите целиком):**
- `cmd/`
- `internal/`

**Файлы:**
- `.gitignore`
- `docker-compose.yaml`
- `docker-compose.dev.yaml`
- `Dockerfile`
- `Dockerfile.dev`
- `go.mod`
- `go.sum`
- `sqlc.yaml`
- `LICENSE`
- `README.md`
- `SETUP.md`
- `CONTRIBUTING.md`
- `DOCKER_GUIDE.md`
- `RAILWAY_DEPLOY.md`
- `DEPLOYMENT_CHECKLIST.md`

### Вариант B: Выберите файлы
1. Нажмите "choose your files"
2. Выберите файлы и папки из списка выше

## Шаг 4: Сохраните
1. Прокрутите вниз страницы
2. В поле "Commit message" введите:
   ```
   Initial commit: Go bot with Uzbek language support
   ```
3. Нажмите зеленую кнопку **"Commit changes"**

## ⚠️ ВАЖНО: НЕ загружайте
- ❌ `.env` - содержит секретные ключи
- ❌ `logs/` - логи
- ❌ `downloads/` - загруженные файлы
- ❌ `private/config.yaml` - конфигурация с секретами
- ❌ `private/cookies/` - куки

Эти файлы уже в `.gitignore`, но убедитесь, что не загружаете их!

## ✅ После загрузки
Ваш код будет на GitHub и готов к деплою на Railway!





