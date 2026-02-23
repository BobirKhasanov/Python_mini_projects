# Music Recognition Feature

This bot now supports music recognition from downloaded videos, similar to the Song Fast Bot example.

## Features

1. **Music Recognition**: Recognize songs from video files using ACRCloud, AudD, Shazamio (optional service), and/or **built-in Shazam (pure Go)** — first success wins
2. **Song Search**: Search for recognized songs on YouTube
3. **Interactive Buttons**: Videos now include a "🎵 Qo'shiqni aniqlash" (Recognize Song) button

## Configuration

Add the following environment variables to enable music recognition:

### ACRCloud API (Primary)
```bash
ACRCLOUD_HOST=identify-eu-west-1.acrcloud.com
ACRCLOUD_ACCESS_KEY=your_access_key
ACRCLOUD_SECRET=your_secret_key
```

### AudD API (Fallback)
```bash
AUDD_TOKEN=your_audd_token
```

### Built-in Shazam (pure Go, no config)
The bot includes a **pure-Go Shazam client** that talks to Shazam's API directly. No API key or separate service needed. It runs in parallel with ACRCloud/AudD when they are configured.

### Shazamio (optional, runs in parallel)
To also use the Python Shazamio service, run it (see `shazamio-service/README.md`) and set:
```bash
SHAZAMIO_SERVICE_URL=http://localhost:8765
```
When multiple recognizers are configured, the bot runs them in parallel and uses the first successful result.

## How It Works

1. **Video Download**: When a user downloads a video, a "🎵 Qo'shiqni aniqlash" button is automatically added to single video messages.

2. **Music Recognition**: When the user clicks the button:
   - The bot downloads the video file
   - Extracts 20 seconds of audio using ffmpeg
   - Runs ACRCloud/AudD and/or Shazamio (in parallel when multiple are configured)
   - Uses the first successful recognition result
   - Displays recognized song information (title, artist, album, year, duration)

3. **Song Search**: After recognition, users can:
   - Click "🔍 Qo'shiqni qidirish" to search for the song
   - View search results with numbered options
   - Download songs (download functionality can be extended)

## API Setup

### ACRCloud Setup
1. Go to https://console.acrcloud.com/
2. Create a project
3. Get your Host, Access Key, and Secret Key
4. Add them to environment variables

### AudD Setup
1. Go to https://dashboard.audd.io/
2. Get your API token
3. Add it to environment variables

## Requirements

- `ffmpeg` must be installed on the system for audio extraction
- Both APIs are optional - the bot will use whichever is configured
- If ACRCloud/AudD and Shazamio are both configured, they run in parallel and the first success is used

## Usage Example

1. User sends a video URL (Instagram, TikTok, etc.)
2. Bot downloads and sends the video with a music recognition button
3. User clicks "🎵 Qo'shiqni aniqlash"
4. Bot recognizes the song and shows information
5. User can search for and download the song

## Implementation Details

- **Audio Extraction**: Uses ffmpeg to extract 20 seconds of audio (MP3, 192kbps, stereo)
- **Recognition**: Tries ACRCloud first, falls back to AudD
- **Search**: Currently uses YouTube search (can be extended with yt-dlp)
- **Buttons**: Added automatically to single video messages

## Future Enhancements

- [ ] Implement actual song download using yt-dlp
- [ ] Add more music sources (SoundCloud, Spotify, etc.)
- [ ] Cache recognition results
- [ ] Support for multiple songs in one video
- [ ] Lyrics display

