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

**Optional:**
- `LOG_LEVEL` - Logging level (default: "info")
- `CACHING` - Enable caching (default: "true")
- `MAX_FILE_SIZE` - Max file size in bytes (default: 1048576000 = 1GB)
- `MAX_DURATION` - Max video duration (default: "1h")
- `NOTIFICATION_CHANNEL_ID` - Telegram channel ID to send download notifications (e.g., "3465322588" - will be automatically converted to channel format)
- `SHAZAMIO_SERVICE_URL` - If you deploy the Shazamio music-recognition service (see below), set this to its public URL (e.g. `https://your-shazamio.up.railway.app`, no trailing slash)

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

### (Optional) Shazamio music recognition

To use Shazamio alongside ACRCloud/AudD (first successful result wins):

1. In the same Railway project, add a **new service**.
2. Connect the **same GitHub repo**, then set **Root Directory** to `shazamio-service` (so Railway builds only that folder and uses its Dockerfile).
3. In the Shazamio service: **Settings** → **Networking** → **Generate domain** to get a URL like `https://xxx.up.railway.app`.
4. In your **bot service** → **Variables**, add:
   - `SHAZAMIO_SERVICE_URL` = `https://xxx.up.railway.app` (the URL from step 3, no trailing slash).

The bot will call this URL only for music recognition; the rest of the bot works without it.

### 3. Dockerfile Configuration

The Dockerfile is already configured for Railway:
- Uses multi-stage build
- Includes FFmpeg and other dependencies
- Exposes necessary ports
- Sets up working directory

### 4. Database Migrations

Migrations will run automatically on startup if configured in the code.

### 5. Verify Deployment

After deployment:
1. Check Railway logs for any errors
2. Test the bot by sending `/start` command
3. Verify database connection in logs
4. Test downloading media from supported platforms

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



