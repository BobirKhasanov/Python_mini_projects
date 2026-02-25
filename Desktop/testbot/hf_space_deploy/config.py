"""Load configuration from environment."""
import os
from pathlib import Path
from dotenv import load_dotenv

load_dotenv()

# Telegram
BOT_TOKEN = os.getenv("BOT_TOKEN", "")
if not BOT_TOKEN:
    raise ValueError("BOT_TOKEN must be set in .env or as environment variable (e.g. Hugging Face Space Secrets)")

# Paths
BASE_DIR = Path(__file__).resolve().parent
DOWNLOADS_DIR = BASE_DIR / os.getenv("DOWNLOADS_DIR", "downloads")
DOWNLOADS_DIR.mkdir(exist_ok=True)

# Limits (govd-style)
MAX_FILE_SIZE_MB = int(os.getenv("MAX_FILE_SIZE", "1000"))
MAX_DURATION = os.getenv("MAX_DURATION", "1h")  # e.g. 1h, 30m

# yt-dlp
YTDLP_OPTS_BASE = {
    "quiet": True,
    "no_warnings": True,
    "extract_flat": False,
    "noplaylist": True,
}
