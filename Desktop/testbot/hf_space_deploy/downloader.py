"""
Media downloader using yt-dlp (govd-style: many platforms).
Also supports YouTube audio-only download with bypass options.
"""
import asyncio
import re
from pathlib import Path
from typing import Optional

import yt_dlp
from config import DOWNLOADS_DIR, MAX_DURATION, YTDLP_OPTS_BASE, MAX_FILE_SIZE_MB

# Duration parsing: 1h, 30m, 90s -> seconds
def _parse_duration(s: str) -> int:
    s = (s or "1h").strip().lower()
    total = 0
    for m in re.finditer(r"(\d+)(h|m|s)", s):
        n, unit = int(m.group(1)), m.group(2)
        if unit == "h":
            total += n * 3600
        elif unit == "m":
            total += n * 60
        else:
            total += n
    return total if total else 3600


def download_media(url: str, out_dir: Optional[Path] = None) -> tuple[Optional[Path], Optional[str]]:
    """
    Download best video/audio from URL (govd-style). Returns (path, error).
    """
    out_dir = out_dir or DOWNLOADS_DIR
    out_dir.mkdir(parents=True, exist_ok=True)
    max_duration = _parse_duration(MAX_DURATION)
    opts = {
        **YTDLP_OPTS_BASE,
        "outtmpl": str(out_dir / "%(id)s.%(ext)s"),
        "format": "best[ext=mp4]/best[ext=webm]/best",
        "max_filesize": MAX_FILE_SIZE_MB * 1024 * 1024,
        "match_filter": yt_dlp.utils.match_filter_func(f"duration < {max_duration}"),
    }
    try:
        with yt_dlp.YoutubeDL(opts) as ydl:
            info = ydl.extract_info(url, download=True)
            if not info:
                return None, "Could not get video info"
            path = ydl.prepare_filename(info)
            return Path(path), None
    except Exception as e:
        return None, str(e)


def download_youtube_audio(
    url_or_query: str,
    out_dir: Optional[Path] = None,
    bypass: bool = True,
) -> tuple[Optional[Path], Optional[str]]:
    """
    Download audio from YouTube (by URL or search query). Uses bypass options.
    Returns (path_to_audio_file, error).
    """
    out_dir = out_dir or DOWNLOADS_DIR
    out_dir.mkdir(parents=True, exist_ok=True)
    # Bypass: use multiple clients and prefer formats that work without PO token
    opts = {
        **YTDLP_OPTS_BASE,
        "outtmpl": str(out_dir / "%(title)s.%(ext)s"),
        "format": "bestaudio/best",
        "postprocessors": [
            {"key": "FFmpegExtractAudio", "preferredcodec": "mp3", "preferredquality": "320"}
        ],
        "noplaylist": True,
    }
    if bypass:
        # Use multiple clients to avoid YouTube throttling/ban; prefer clients that work without PO token
        opts["extractor_args"] = {"youtube": {"player_client": ["android", "web", "ios", "mweb"]}}
        opts["socket_timeout"] = 30
        opts["retries"] = 5
    # If it looks like a search query (no URL), search YouTube
    if not url_or_query.strip().startswith(("http://", "https://", "www.")):
        opts["default_search"] = "ytsearch1"
        url_or_query = url_or_query.strip()
    # Use id in path so we know exact output after FFmpegExtractAudio -> .mp3
    opts["outtmpl"] = str(out_dir / "yt_%(id)s.%(ext)s")
    try:
        with yt_dlp.YoutubeDL(opts) as ydl:
            info = ydl.extract_info(url_or_query, download=True)
            if not info:
                return None, "Could not get audio info"
            # For playlists/search, first entry is in 'entries'; use its id
            if info.get("entries"):
                first = info["entries"][0] if isinstance(info["entries"], list) else next(iter(info["entries"]), None)
                info = first or info
            vid = info.get("id") or "audio"
            mp3_path = out_dir / f"yt_{vid}.mp3"
            if mp3_path.exists():
                return mp3_path, None
            # Fallback: any file with this id (e.g. no ffmpeg, left as m4a)
            for p in out_dir.glob(f"yt_{vid}.*"):
                if p.suffix.lower() in (".mp3", ".m4a", ".opus", ".webm"):
                    return p, None
            return None, "Downloaded file not found"
    except Exception as e:
        return None, str(e)


async def download_media_async(url: str, out_dir: Optional[Path] = None) -> tuple[Optional[Path], Optional[str]]:
    return await asyncio.to_thread(download_media, url, out_dir)


async def download_youtube_audio_async(
    url_or_query: str,
    out_dir: Optional[Path] = None,
    bypass: bool = True,
) -> tuple[Optional[Path], Optional[str]]:
    return await asyncio.to_thread(download_youtube_audio, url_or_query, out_dir, bypass)
