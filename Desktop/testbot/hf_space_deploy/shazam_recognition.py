"""
Song recognition from video/audio files using Shazamio.
Extracts audio from video if needed, then recognizes with Shazam.
"""
import asyncio
import subprocess
import tempfile
from pathlib import Path
from typing import Optional

from shazamio import Shazam


def extract_audio_from_video(video_path: Path, out_path: Optional[Path] = None) -> Optional[Path]:
    """Extract audio to a temp file using ffmpeg. Returns path to audio file or None."""
    out_path = out_path or Path(tempfile.mktemp(suffix=".mp3"))
    try:
        subprocess.run(
            [
                "ffmpeg", "-y", "-i", str(video_path),
                "-vn", "-acodec", "libmp3lame", "-q:a", "2",
                str(out_path),
            ],
            check=True,
            capture_output=True,
            timeout=120,
        )
        return out_path if out_path.exists() else None
    except (subprocess.CalledProcessError, FileNotFoundError, subprocess.TimeoutExpired):
        return None


async def recognize_song(file_path: Path) -> Optional[dict]:
    """
    Recognize song from a video or audio file.
    Returns dict with track, subtitle, title, etc. or None if not recognized.
    """
    path = Path(file_path)
    if not path.exists():
        return None
    # Shazamio works best with audio; for video extract first
    audio_path = path
    temp_audio = None
    if path.suffix.lower() in (".mp4", ".webm", ".mkv", ".mov", ".avi", ".m4a"):
        temp_audio = extract_audio_from_video(path)
        if temp_audio is None:
            return None
        audio_path = temp_audio
    try:
        shazam = Shazam()
        result = await shazam.recognize(str(audio_path))
        if not result:
            return None
        # Result structure: { "track": { "title", "subtitle", "url", "images", ... }, ... }
        return result
    except Exception:
        return None
    finally:
        if temp_audio and temp_audio.exists():
            try:
                temp_audio.unlink()
            except OSError:
                pass
