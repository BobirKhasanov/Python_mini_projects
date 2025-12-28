# 🐳 Step-by-Step Docker Guide

## Prerequisites Check ✅

Before starting, ensure:
- ✅ Docker Desktop is running (you can see "Engine running" in the status bar)
- ✅ Docker and Docker Compose are installed
- ✅ `.env` file exists with your bot token and admin ID

## Step-by-Step Instructions

### Step 1: Verify Configuration

First, let's make sure your `.env` file is properly configured:

```bash
cd /Users/bobir/Desktop/bot
cat .env | grep -E "BOT_TOKEN|ADMINS"
```

You should see:
```
BOT_TOKEN=8584806874:AAGD9PzgiC2bGfIfqJdmpIxI04nYkVrKieY
ADMINS=1895441858
```

### Step 2: Start the Bot with Docker Compose

Run this command in your terminal:

```bash
docker-compose up -d
```

**What this does:**
- `up` - Starts all services defined in `docker-compose.yaml`
- `-d` - Runs in detached mode (in the background)

**Expected output:**
- Downloads the PostgreSQL image (if not already downloaded)
- Downloads the bot image `govdbot/govd:main` (if not already downloaded)
- Creates a network for the containers
- Starts the database container
- Waits for database to be healthy
- Starts the bot container

### Step 3: Monitor the Startup

Watch the logs to see if everything starts correctly:

```bash
docker-compose logs -f bot
```

**What to look for:**
- ✅ "bot started with username: @your_bot_username"
- ✅ "database connection successful"
- ✅ No error messages

**To exit the logs view:** Press `Ctrl+C`

### Step 4: Verify Containers are Running

Check that both containers are running:

```bash
docker-compose ps
```

**Expected output:**
```
NAME      IMAGE                  STATUS
bot       govdbot/govd:main      Up X minutes
db        postgres:latest        Up X minutes (healthy)
```

You can also check in Docker Desktop:
- Open Docker Desktop
- Click on "Containers" in the left sidebar
- You should see two containers: `bot` and `db`
- Both should show "Running" status

### Step 5: Test Your Bot

1. Open Telegram on your phone or desktop
2. Search for your bot using the bot token username (or the bot handle if you know it)
3. Send `/start` command
4. The bot should respond with a welcome message

### Step 6: Test Media Download

Try sending a URL from a supported platform:
- YouTube: `https://www.youtube.com/watch?v=...`
- Instagram: `https://www.instagram.com/p/...`
- TikTok: `https://www.tiktok.com/@...`
- Twitter: `https://twitter.com/.../status/...`

The bot should download and send the media back to you.

## 📊 Useful Commands

### View Logs
```bash
# View bot logs
docker-compose logs -f bot

# View database logs
docker-compose logs -f db

# View all logs
docker-compose logs -f
```

### Stop the Bot
```bash
docker-compose down
```

### Restart the Bot
```bash
docker-compose restart bot
```

### Stop and Remove Everything (including volumes)
```bash
docker-compose down -v
```

### Check Container Status
```bash
docker-compose ps
```

### Access Bot Container Shell (for debugging)
```bash
docker-compose exec bot sh
```

### Access Database (if needed)
```bash
docker-compose exec db psql -U govd -d govd
```

## 🔍 Troubleshooting

### Issue: "Cannot connect to Docker daemon"
**Solution:** Make sure Docker Desktop is running. Check the status bar - it should say "Engine running".

### Issue: "Image not found" or "Pull access denied"
**Solution:** The image `govdbot/govd:main` should be publicly available. If it's not, you may need to build it locally:
```bash
docker-compose build
```

### Issue: Bot not responding
**Check:**
1. View logs: `docker-compose logs -f bot`
2. Verify bot token is correct in `.env`
3. Check if bot container is running: `docker-compose ps`

### Issue: Database connection errors
**Check:**
1. Ensure database container is healthy: `docker-compose ps`
2. Check database logs: `docker-compose logs db`
3. Verify database credentials in `.env` match `docker-compose.yaml`

### Issue: Port already in use
**Solution:** If ports 8080 or 6060 are in use, you can change them in `.env`:
```env
METRICS_PORT=8081
PROFILER_PORT=6061
```

## 🎯 Next Steps

Once your bot is running:
1. ✅ Test with different social media URLs
2. ✅ Configure settings with `/settings` command
3. ✅ Check statistics with `/stats` command (admin only)
4. ✅ Customize extractors in `private/config.yaml` if needed

## 📝 Notes

- The bot runs in the background, so you can close the terminal
- Logs are saved to `./logs` directory
- Downloads are saved to `./downloads` directory
- Database data persists in a Docker volume named `db`
- To update the bot, pull the latest image: `docker-compose pull && docker-compose up -d`

---

**Your bot should now be running! 🎉**

If you encounter any issues, check the logs first: `docker-compose logs -f bot`

