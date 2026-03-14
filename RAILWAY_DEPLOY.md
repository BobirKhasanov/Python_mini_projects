# 🚀 Railway Deployment Guide

## ✅ Pre-deployment Checklist

### 1. Required Environment Variables
Set these in Railway dashboard:

**Required:**
- `BOT_TOKEN` - Your Telegram bot token (from @BotFather)
- `ADMINS` - Comma-separated admin user IDs (e.g., "1895441858")

**Database (PostgreSQL):**
- `DB_HOST` - Database host (Railway will provide this)
- `DB_PORT` - Database port (usually 5432)
- `DB_NAME` - Database name (e.g., "railway")
- `DB_USER` - Database user (Railway will provide)
- `DB_PASSWORD` - Database password (Railway will provide)

**Optional (music recognition):**
- `SHAZAMIO_SERVICE_URL` - URL of the Shazamio HTTP service (used first for song recognition)
- ACRCloud and/or AudD credentials - fallback recognition (see MUSIC_RECOGNITION.md)

**Donate & Premium (Telegram Stars):**
- Enable **Payments** for your bot in @BotFather (Bot Settings → Payments) so `/donate` and `/premium` (99 Stars) work. Without this, invoice requests will fail.

**Optional:**
- `LOG_LEVEL` - Logging level (default: "info")
- `CACHING` - Enable caching (default: "true")
- `MAX_FILE_SIZE` - Max file size in bytes (default: 1048576000 = 1GB)
- `MAX_DURATION` - Max video duration (default: "1h")
- `NOTIFICATION_CHANNEL_ID` - Telegram channel ID to send download notifications (e.g., "3465322588" - will be automatically converted to channel format)

### 2. Railway Setup Steps

1. **Create New Project on Railway**
   - Go to https://railway.app
   - Click "New Project"
   - Select "Deploy from GitHub repo"
   - Choose your repository: `BobirKhasanov/savebot`

2. **Add PostgreSQL Database**
   - In your Railway project, click "New"
   - Select "Database" → "PostgreSQL"
   - Railway will automatically set `DATABASE_URL` and other DB variables

3. **Configure Environment Variables**
   - Go to your service → "Variables"
   - Add all required variables listed above
   - Make sure `BOT_TOKEN` and `ADMINS` are set

4. **Deploy Settings**
   - Railway will auto-detect the Dockerfile
   - Build command: (automatic)
   - Start command: (automatic from Dockerfile)

5. **Deploy**
   - Railway will automatically deploy on every push to `main` branch
   - Or click "Deploy" to trigger manual deployment

### 3. Dockerfile Configuration

The Dockerfile is already configured for Railway:
- Uses multi-stage build
- Includes FFmpeg and other dependencies
- Exposes necessary ports
- Sets up working directory

### 4. Database Migrations

Migrations run automatically on every deploy: when the bot starts, `database.Init()` runs all pending migrations (including the `premium_until` column for /premium). No extra step needed on Railway.

### 5. Verify Deployment

After deployment:
1. Check Railway logs for any errors
2. Test the bot by sending `/start` command
3. Verify database connection in logs
4. Test downloading media from supported platforms
5. If you enabled Payments in @BotFather, test `/premium` and `/donate` (Telegram Stars)

## 🔧 Troubleshooting

**Bot not responding:**
- Check `BOT_TOKEN` is correct
- Verify bot is not stopped in @BotFather
- Check Railway logs for errors

**Database connection errors:**
- Verify all DB_* variables are set
- Check PostgreSQL service is running in Railway
- Verify database credentials

**Build failures:**
- Check Dockerfile syntax
- Verify all dependencies in go.mod
- Check Railway build logs

## 📝 Notes

- The bot is configured to work in Uzbek language by default
- All media will have caption: "📥 @savefasterbot orqali yuklab olindi."
- Welcome message is in Uzbek
- Settings button has been removed
- Only "Add to group" button is shown



