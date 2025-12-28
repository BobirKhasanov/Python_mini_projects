# Telegram Media Downloader Bot - Setup Guide

## ✅ Configuration Complete

Your bot has been configured with:
- **Bot Token**: `8584806874:AAGD9PzgiC2bGfIfqJdmpIxI04nYkVrKieY`
- **Admin ID**: `1895441858`

## 🚀 Quick Start

### Option 1: Using Docker Compose (Recommended)

1. **Start the bot:**
   ```bash
   docker-compose up -d
   ```

2. **View logs:**
   ```bash
   docker-compose logs -f bot
   ```

3. **Stop the bot:**
   ```bash
   docker-compose down
   ```

### Option 2: Development Mode

1. **Start with hot-reload:**
   ```bash
   docker-compose -f docker-compose.dev.yaml up -d
   ```

2. **View logs:**
   ```bash
   docker-compose -f docker-compose.dev.yaml logs -f bot
   ```

### Option 3: Local Development

1. **Prerequisites:**
   - Go 1.24+ installed
   - PostgreSQL running (or use Docker for DB only)
   - FFmpeg installed in PATH

2. **Install dependencies:**
   ```bash
   go mod download
   ```

3. **Run database migrations:**
   ```bash
   # Make sure PostgreSQL is running
   # The bot will automatically run migrations on startup
   ```

4. **Run the bot:**
   ```bash
   go run cmd/main.go
   ```

## 📋 Configuration Files

### `.env` File
Contains all environment variables including:
- Bot token and admin ID
- Database credentials
- Optional settings (proxy, limits, etc.)

### `private/config.yaml`
Contains extractor-specific configurations for:
- YouTube, Instagram, TikTok, Twitter, Reddit, etc.
- Proxy settings per extractor
- Custom instances

## 🎯 Supported Platforms

The bot supports downloading media from:
- ✅ YouTube
- ✅ Instagram
- ✅ TikTok
- ✅ Twitter/X
- ✅ Reddit
- ✅ Pinterest
- ✅ SoundCloud
- ✅ Threads
- ✅ 9GAG

## 📱 Usage

1. **Start a chat** with your bot on Telegram
2. **Send a URL** from any supported platform
3. The bot will automatically download and send the media

### Commands:
- `/start` - Start the bot and see welcome message
- `/settings` - Configure bot settings
- `/stats` - View statistics (admin only)
- `/extractors` - View available extractors

## 🔧 Advanced Configuration

### Environment Variables

Edit `.env` to customize:

```env
# Database (if not using Docker)
DB_HOST=localhost
DB_PORT=5432
DB_NAME=govd
DB_USER=govd
DB_PASSWORD=your_password

# Limits
MAX_DURATION=1h          # Maximum video duration
MAX_FILE_SIZE=1073741824 # Maximum file size in bytes (1GB)

# Proxy (optional)
PROXY=http://proxy.example.com:8080

# Language
DEFAULT_LANGUAGE=en
AUTOMATIC_LANGUAGE_DETECTION=true
```

### Extractor Configuration

Edit `private/config.yaml` to configure individual extractors:

```yaml
instagram:
  proxy: http://localhost:8080
  download_proxy: http://localhost:8081

tiktok:
  proxy: http://localhost:8080
  impersonate: true
```

## 🐛 Troubleshooting

### Bot not responding?
- Check logs: `docker-compose logs -f bot`
- Verify bot token is correct in `.env`
- Ensure database is running and accessible

### Downloads failing?
- Check if FFmpeg is installed
- Verify internet connection
- Check extractor-specific configuration in `private/config.yaml`

### Database errors?
- Ensure PostgreSQL is running
- Check database credentials in `.env`
- Verify database is accessible from bot container

## 📊 Monitoring

- **Metrics**: Available at `http://localhost:8080/metrics` (if METRICS_PORT is set)
- **Profiler**: Available at `http://localhost:6060` (if PROFILER_PORT is set)

## 🔒 Security Notes

- ⚠️ **Never commit `.env` file** - it contains sensitive credentials
- The `.env` file is already in `.gitignore`
- Change default database password in production
- Consider using environment-specific configurations

## 📚 Additional Resources

- [Official Documentation](https://github.com/govdbot/govd/wiki)
- [Support Chat](https://t.me/govdsupport)

---

**Your bot is ready to use!** 🎉

Start it with `docker-compose up -d` and begin downloading media from social platforms.

