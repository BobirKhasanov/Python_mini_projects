# Shazamio recognition service

Optional Python microservice for music recognition. The Go bot calls this when `SHAZAMIO_SERVICE_URL` is set. It runs in parallel with ACRCloud/AudD; the bot uses the first successful result.

## Running on Railway (same project as the bot)

The bot runs on Railway, so deploy this as a **second service** in the same project:

1. In your Railway project, click **New** → **Git Repo** (or **Empty Service** if you already have the repo).
2. If adding from the same repo: select the same repo, then set **Root Directory** to `shazamio-service` (so only this folder is built).
3. Railway will use the Dockerfile in this folder. Add a **public domain** in the Shazamio service: Settings → Networking → Generate domain (e.g. `your-shazamio.up.railway.app`).
4. In your **Go bot service** → Variables, add:
   ```bash
   SHAZAMIO_SERVICE_URL=https://your-shazamio.up.railway.app
   ```
   Use the exact URL Railway shows (with `https://`). No trailing slash.

Services in the same project can also use **private networking**: if the Shazamio service name is `shazamio`, set `SHAZAMIO_SERVICE_URL=http://shazamio:PORT` where PORT is the internal port (Railway sets `PORT`; internal hostname is the service name). Prefer the public HTTPS URL if both services are in the same project.

## Local setup

```bash
cd shazamio-service
pip install -r requirements.txt
uvicorn main:app --host 0.0.0.0 --port 8765
```

For the Go bot locally, set:

```bash
SHAZAMIO_SERVICE_URL=http://localhost:8765
```

## API

- **POST /recognize** — multipart form with `audio` file (WAV, MP3, etc.). Returns `{ "artist": "...", "title": "..." }` or 404/500.
- **GET /health** — health check.
