# Shazamio recognition service

HTTP service for music recognition using [Shazamio](https://github.com/dotX12/ShazamIO) (Python). The Go bot calls it when `SHAZAMIO_SERVICE_URL` is set.

## Endpoints

- `GET /health` — health check
- `POST /recognize` — multipart form with field `file` (audio file). Returns JSON: `{ "title", "artist", "album", "duration", "year", "source": "shazamio" }`

## Run locally

```bash
pip install -r requirements.txt
uvicorn main:app --reload --port 8000
```

## Deploy on Railway

1. In your Railway project, add a **new service**.
2. Connect the same repo; set **Root Directory** to `shazamio-service` (or build context so the Dockerfile at `shazamio-service/Dockerfile` is used).
3. Railway will detect the Dockerfile and deploy. It assigns a public URL (e.g. `https://shazamio-xxx.railway.app`).
4. In the **Go bot** service, set env var **`SHAZAMIO_SERVICE_URL`** to that URL (e.g. `https://shazamio-xxx.railway.app`).

No API key required; the service is called from your bot only.
