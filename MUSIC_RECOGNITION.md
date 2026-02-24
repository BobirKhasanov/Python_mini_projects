# Music Recognition Feature

This bot supports music recognition from downloaded videos.

## Features

1. **Music Recognition**: Recognize songs from video files. The bot tries **Shazamio** first (when `SHAZAMIO_SERVICE_URL` is set), then **ACRCloud**, then **AudD** as fallback.
2. **Song Search**: Search for recognized songs on YouTube
3. **Interactive Buttons**: Videos include a "🎵 Qo'shiqni aniqlash" (Recognize Song) button

## Configuration

Add the following environment variables to enable music recognition:

### Shazamio (recommended, first)
Set **`SHAZAMIO_SERVICE_URL`** to the URL of your Shazamio HTTP service (e.g. the FastAPI service in `shazamio-service/`). Used **first** when configured.

### ACRCloud (fallback)
```bash
ACRCLOUD_HOST=identify-eu-west-1.acrcloud.com
ACRCLOUD_ACCESS_KEY=your_access_key
ACRCLOUD_SECRET=your_secret_key
```

### AudD (fallback)
```bash
AUDD_TOKEN=your_audd_token
```

## How It Works

1. **Video Download**: When a user downloads a video, a "🎵 Qo'shiqni aniqlash" button is added to single video messages.

2. **Music Recognition**: When the user clicks the button:
   - The bot downloads the video file
   - Extracts audio using ffmpeg
   - Tries Shazamio first, then ACRCloud/AudD if needed
   - Displays recognized song information (title, artist, album, year, duration)

3. **Song Search**: After recognition, users can search for the song and download.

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

- `ffmpeg` must be installed for audio extraction
- At least one of: Shazamio service URL, ACRCloud credentials, or AudD token
- Recognition order: Shazamio → ACRCloud → AudD
