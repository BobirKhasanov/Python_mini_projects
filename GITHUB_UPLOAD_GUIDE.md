# 📤 Инструкция: Загрузка файлов на GitHub через веб-интерфейс

## Шаг 1: Откройте репозиторий
1. Перейдите на: https://github.com/BobirKhasanov/savebot
2. Если репозиторий пустой, он будет создан автоматически

## Шаг 2: Загрузите файлы
1. Нажмите кнопку **"Add file"** (вверху справа)
2. Выберите **"Upload files"**

## Шаг 3: Перетащите или выберите файлы

### 📁 Папки (загрузите целиком):
- `cmd/` - вся папка
- `internal/` - вся папка

### 📄 Отдельные файлы:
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

## Шаг 4: Сохраните
1. Прокрутите вниз
2. Введите сообщение коммита: `Initial commit: Go bot with Uzbek language support`
3. Нажмите **"Commit changes"**

## ⚠️ ВАЖНО: НЕ загружайте эти файлы/папки:
- ❌ `.env` - содержит секретные ключи
- ❌ `logs/` - логи
- ❌ `downloads/` - загруженные файлы
- ❌ `private/config.yaml` - конфигурация с секретами
- ❌ `private/cookies/` - куки

Эти файлы уже в `.gitignore`, но убедитесь, что не загружаете их!

## ✅ После загрузки
Ваш код будет доступен на: https://github.com/BobirKhasanov/savebot

Вы сможете:
- Клонировать: `git clone https://github.com/BobirKhasanov/savebot.git`
- Использовать для деплоя
- Поделиться кодом
