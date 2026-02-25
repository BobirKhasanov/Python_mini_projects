"""
Telegram bot: govd-style media download + Shazamio recognition + YouTube song download.
"""
import os
import re
from pathlib import Path

from telegram import Update, InlineKeyboardButton, InlineKeyboardMarkup
from telegram.error import Conflict
from telegram.ext import (
    Application,
    CommandHandler,
    MessageHandler,
    CallbackQueryHandler,
    ContextTypes,
    filters,
)
from telegram.constants import ChatAction

from config import BOT_TOKEN, DOWNLOADS_DIR
from downloader import download_media_async, download_youtube_audio_async
from shazam_recognition import recognize_song

# URL pattern for media links (YouTube, Instagram, TikTok, etc.)
URL_PATTERN = re.compile(
    r"https?://(?:www\.)?(?:youtube\.com|youtu\.be|instagram\.com|tiktok\.com|twitter\.com|x\.com|facebook\.com|fb\.watch|vk\.com|reddit\.com|twitch\.tv|soundcloud\.com|spotify\.com|[\w.-]+\.(?:com|io|tv))/[^\s]+",
    re.IGNORECASE,
)


async def start(update: Update, context: ContextTypes.DEFAULT_TYPE) -> None:
    await update.message.reply_text(
        "Hi! I'm a media downloader bot (govd-style).\n\n"
        "• Send me a *link* and I'll download and send the media (YouTube, Instagram, TikTok, etc.).\n"
        "• Send me a *video or voice message* → I'll recognize the song and send you the audio from YouTube.\n"
        "• Use /song &lt;name or YouTube URL&gt; to download audio from YouTube (with bypass).\n\n"
        "Commands: /start /help /song /recognize",
        parse_mode="HTML",
    )


async def help_cmd(update: Update, context: ContextTypes.DEFAULT_TYPE) -> None:
    await update.message.reply_text(
        "**Commands:**\n"
        "/start - Welcome\n"
        "/song &lt;query or YouTube URL&gt; - Download audio from YouTube (bypass)\n"
        "/recognize - Reply to a video/voice/audio message to identify the song (Shazam)\n\n"
        "**Usage:**\n"
        "• Paste any supported media link → I download and send the file.\n"
        "• Send a video or voice message → I recognize the song and automatically send the audio from YouTube.",
        parse_mode="HTML",
    )


async def handle_url(update: Update, context: ContextTypes.DEFAULT_TYPE) -> None:
    text = (update.message.text or "").strip()
    urls = URL_PATTERN.findall(text)
    if not urls:
        return
    url = urls[0]
    msg = update.message
    await msg.chat.send_action(ChatAction.UPLOAD_VIDEO)
    path, err = await download_media_async(url, DOWNLOADS_DIR)
    if err:
        await msg.reply_text(f"Download failed: {err}")
        return
    try:
        ext = path.suffix.lower()
        if ext in (".mp4", ".webm", ".mkv", ".mov"):
            with open(path, "rb") as f:
                await msg.reply_video(video=f, supports_streaming=True)
        elif ext in (".mp3", ".m4a", ".ogg", ".wav"):
            with open(path, "rb") as f:
                await msg.reply_audio(audio=f)
        else:
            with open(path, "rb") as f:
                await msg.reply_document(document=f)
    except Exception as e:
        await msg.reply_text(f"Send failed: {e}")
        return

    # Recognize song from the downloaded video/audio and send from YouTube
    if ext in (".mp4", ".webm", ".mkv", ".mov", ".m4a", ".mp3", ".ogg", ".wav"):
        await msg.chat.send_action(ChatAction.TYPING)
        result = await recognize_song(path)
        if result and "track" in result:
            track = result.get("track", {})
            title = track.get("title", "Unknown")
            subtitle = track.get("subtitle", "Unknown artist")
            search_query = f"{subtitle} {title}"
            await msg.reply_text(f"🎵 {title} — {subtitle}\nDownloading from YouTube…")
            await msg.chat.send_action(ChatAction.UPLOAD_VOICE)
            audio_path, dl_err = await download_youtube_audio_async(search_query, DOWNLOADS_DIR, bypass=True)
            if not dl_err and audio_path:
                try:
                    with open(audio_path, "rb") as f:
                        await msg.reply_audio(audio=f, title=title[:30], performer=subtitle[:30])
                except Exception as e:
                    await msg.reply_text(f"Send audio failed: {e}")
                try:
                    audio_path.unlink(missing_ok=True)
                except OSError:
                    pass
            else:
                await msg.reply_text(f"YouTube download failed: {dl_err or 'unknown'}")

    try:
        path.unlink(missing_ok=True)
    except OSError:
        pass


async def cmd_song(update: Update, context: ContextTypes.DEFAULT_TYPE) -> None:
    query = " ".join((context.args or [])).strip()
    if not query:
        await update.message.reply_text("Usage: /song <search query or YouTube URL>")
        return
    await update.message.chat.send_action(ChatAction.UPLOAD_VOICE)
    path, err = await download_youtube_audio_async(query, DOWNLOADS_DIR, bypass=True)
    if err:
        await update.message.reply_text(f"YouTube download failed: {err}")
        return
    try:
        await update.message.reply_audio(audio=open(path, "rb"))
    except Exception as e:
        await update.message.reply_text(f"Send failed: {e}")
    finally:
        try:
            path.unlink(missing_ok=True)
        except OSError:
            pass


def _get_media_file_from_message(msg):
    """Get (file_obj, suffix) from message if it has video/voice/audio, else (None, None)."""
    if msg.video:
        return msg.video, Path(getattr(msg.video, "file_name", "") or "").suffix or ".mp4"
    if msg.voice:
        return msg.voice, ".ogg"
    if msg.video_note:
        return msg.video_note, ".mp4"
    if msg.audio:
        return msg.audio, Path(getattr(msg.audio, "file_name", "") or "").suffix or ".m4a"
    if msg.document and getattr(msg.document, "mime_type", "").startswith(("audio/", "video/")):
        return msg.document, Path(msg.document.file_name or "").suffix or ".bin"
    return None, None


async def handle_video_or_voice(update: Update, context: ContextTypes.DEFAULT_TYPE) -> None:
    """When user sends a video/voice, recognize the song and automatically download from YouTube and send."""
    msg = update.message
    file_obj, suffix = _get_media_file_from_message(msg)
    if not file_obj:
        return
    await msg.chat.send_action(ChatAction.TYPING)
    file = await context.bot.get_file(file_obj.file_id)
    local = DOWNLOADS_DIR / f"auto_{msg.message_id}{suffix}"
    await file.download_to_drive(local)
    try:
        result = await recognize_song(local)
    finally:
        try:
            local.unlink(missing_ok=True)
        except OSError:
            pass
    if not result or "track" not in result:
        await msg.reply_text("Could not recognize the song. Try a clearer clip or use /recognize after sending.")
        return
    track = result.get("track", {})
    title = track.get("title", "Unknown")
    subtitle = track.get("subtitle", "Unknown artist")
    search_query = f"{subtitle} {title}"
    await msg.reply_text(f"🎵 {title} — {subtitle}\nDownloading from YouTube…")
    await msg.chat.send_action(ChatAction.UPLOAD_VOICE)
    path, err = await download_youtube_audio_async(search_query, DOWNLOADS_DIR, bypass=True)
    if err:
        await msg.reply_text(f"YouTube download failed: {err}")
        return
    try:
        await msg.reply_audio(audio=open(path, "rb"), title=title[:30], performer=subtitle[:30])
    except Exception as e:
        await msg.reply_text(f"Send failed: {e}")
    finally:
        try:
            path.unlink(missing_ok=True)
        except OSError:
            pass


async def cmd_recognize(update: Update, context: ContextTypes.DEFAULT_TYPE) -> None:
    # Can be used as reply to a message with video/voice/audio, or on the same message if it has attachment
    target = update.message.reply_to_message if update.message.reply_to_message else update.message
    if not target:
        await update.message.reply_text("Reply to a video or voice message, or send a video/voice and use /recognize.")
        return
    video = target.video or target.document
    voice = target.voice
    audio = target.audio
    file = None
    if video:
        file = await context.bot.get_file(video.file_id)
    elif voice:
        file = await context.bot.get_file(voice.file_id)
    elif audio:
        file = await context.bot.get_file(audio.file_id)
    if not file:
        await update.message.reply_text("No video or audio in that message. Reply to a video/voice/audio.")
        return
    await update.message.chat.send_action(ChatAction.TYPING)
    local = DOWNLOADS_DIR / f"recognize_{target.message_id}{Path(file.file_path or '').suffix or '.ogg'}"
    await file.download_to_drive(local)
    try:
        result = await recognize_song(local)
    finally:
        try:
            local.unlink(missing_ok=True)
        except OSError:
            pass
    if not result or "track" not in result:
        await update.message.reply_text("Could not recognize the song. Try a clearer audio clip.")
        return
    track = result.get("track", {})
    title = track.get("title", "Unknown")
    subtitle = track.get("subtitle", "Unknown artist")
    url = track.get("url", "")
    images = track.get("images") or {}
    cover = (images.get("coverart") or images.get("coverarthq")) if isinstance(images, dict) else None
    text = f"🎵 {title}\n👤 {subtitle}"
    if url:
        text += f"\n🔗 {url}"
    # Offer to download from YouTube (callback_data max 64 bytes)
    search_query = f"{subtitle} {title}"[:58]
    keyboard = InlineKeyboardMarkup([
        [InlineKeyboardButton("Download from YouTube", callback_data=f"ytdl|{search_query}")],
    ])
    if cover:
        try:
            await update.message.reply_photo(photo=cover, caption=text, reply_markup=keyboard)
        except Exception:
            await update.message.reply_text(text, reply_markup=keyboard)
    else:
        await update.message.reply_text(text, reply_markup=keyboard)


async def callback_ytdl(update: Update, context: ContextTypes.DEFAULT_TYPE) -> None:
    query = update.callback_query
    await query.answer()
    data = (query.data or "").strip()
    if not data.startswith("ytdl|"):
        return
    search = data[5:].strip()
    if not search:
        await query.edit_message_text("No search query.")
        return
    await query.edit_message_text("Downloading from YouTube…")
    path, err = await download_youtube_audio_async(search, DOWNLOADS_DIR, bypass=True)
    if err:
        await query.edit_message_text(f"YouTube download failed: {err}")
        return
    try:
        await context.bot.send_audio(chat_id=query.message.chat_id, audio=open(path, "rb"))
        await query.edit_message_text("Done.")
    except Exception as e:
        await query.edit_message_text(f"Send failed: {e}")
    finally:
        try:
            path.unlink(missing_ok=True)
        except OSError:
            pass


def main() -> None:
    app = Application.builder().token(BOT_TOKEN).build()
    app.add_handler(CommandHandler("start", start))
    app.add_handler(CommandHandler("help", help_cmd))
    app.add_handler(CommandHandler("song", cmd_song))
    app.add_handler(CommandHandler("recognize", cmd_recognize))
    app.add_handler(
        MessageHandler(
            filters.VIDEO | filters.VOICE | filters.VIDEO_NOTE | filters.AUDIO,
            handle_video_or_voice,
        )
    )
    app.add_handler(MessageHandler(filters.TEXT & ~filters.COMMAND, handle_url))
    app.add_handler(CallbackQueryHandler(callback_ytdl, pattern=re.compile(r"^ytdl\|")))

    async def on_application_error(_app: Application, ctx: ContextTypes.DEFAULT_TYPE) -> None:
        err = ctx.error
        if isinstance(err, Conflict):
            print("Another bot instance is running. Stop it (e.g. pkill -f 'python.*bot.py') and try again.")
            os._exit(1)

    app.add_error_handler(on_application_error)
    print("Bot is running. Send /start to your bot in Telegram. Press Ctrl+C to stop.")
    app.run_polling(allowed_updates=Update.ALL_TYPES, drop_pending_updates=True)


if __name__ == "__main__":
    main()
