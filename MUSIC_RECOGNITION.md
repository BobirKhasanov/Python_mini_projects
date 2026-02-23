# Music Recognition Feature

This bot now supports music recognition from downloaded videos, similar to the Song Fast Bot example.

## Features

1. **Music Recognition**: Recognize songs from video files. The bot tries **AcoustID** (Chromaprint + AcoustID API, free) first when configured, then **Shazam** (Node/Go), then ACRCloud/AudD.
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

### AcoustID (Chromaprint + AcoustID API) — first when set
Set **`ACOUSTID_API_KEY`** (free key from [acoustid.org/new-application](https://acoustid.org/new-application)). The bot uses **fpcalc** (Chromaprint) to fingerprint the audio and the AcoustID API to look up MusicBrainz metadata. Used **first** when configured; no per-request cost. Requires **fpcalc** on PATH (Docker image includes it).

### Built-in Shazam (Node/Go)
If AcoustID is not configured or returns no match, the bot tries **Shazam** (Node + shazam-api by default, fallback to Go). No Shazam API key needed. If Shazam fails, it falls back to ACRCloud/AudD when configured.

### Node.js signature (default)
Shazam signature is generated via [node-shazam-api](https://github.com/asivery/node-shazam-api) by default (Node is tried first; on failure the bot falls back to the Go signature).

- **Docker/Railway**: The Dockerfile installs Node.js and `node-shazam-api` (from GitHub) in `/app/node_shazam` and sets `NODE_PATH`, so the built image has the known-good signature path without extra config.
- **Local**: Install Node.js and run `npm install` in the repo’s `shazam-node/` directory (or put `node-shazam-api` on `NODE_PATH`). The bot will call `node` to build the fingerprint; if that fails, it uses the Go implementation.

To use **Go-only** (no Node), set `SHAZAM_USE_NODE_SIGNATURE=0` (or `false`/`no`).

## How It Works

1. **Video Download**: When a user downloads a video, a "🎵 Qo'shiqni aniqlash" button is automatically added to single video messages.

2. **Music Recognition**: When the user clicks the button:
   - The bot downloads the video file
   - Extracts 20 seconds of audio using ffmpeg
   - Tries Shazam (Go) first, then ACRCloud/AudD if needed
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
- Recognition order: AcoustID (if key set) → Shazam → ACRCloud/AudD

## Usage Example

1. User sends a video URL (Instagram, TikTok, etc.)
2. Bot downloads and sends the video with a music recognition button
3. User clicks "🎵 Qo'shiqni aniqlash"
4. Bot recognizes the song and shows information
5. User can search for and download the song

## Implementation Details

- **Audio Extraction**: Uses ffmpeg to extract up to 12 seconds of 16 kHz mono s16le for Shazam (same as node-shazam-api); 20 seconds for ACRCloud path.
- **Shazam pipeline**: 12 s segment → Hanning 2048, step 128 → FFT magnitude → peak recognition (fft-46 vs fft-49 neighbors and spread FFTs) → bands 250–520, 520–1450, 1450–3500, 3500–5500 Hz → binary encoding (CRC32, TLV peaks) → base64 data URI. Aligned with node-shazam-api (algorithm.ts, signature-format.ts).
- **Recognition**: Tries AcoustID → Shazam → ACRCloud/AudD
- **Search**: Currently uses YouTube search (can be extended with yt-dlp)
- **Buttons**: Added automatically to single video messages

## Future Enhancements

- [ ] Implement actual song download using yt-dlp
- [ ] Add more music sources (SoundCloud, Spotify, etc.)
- [ ] Cache recognition results
- [ ] Support for multiple songs in one video
- [ ] Lyrics display

