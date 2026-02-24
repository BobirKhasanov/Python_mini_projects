"""
Shazamio HTTP service for music recognition.
POST /recognize with multipart file (field "file") or form field "url".
Returns JSON: { "title", "artist", "album", "duration", "year", "source" }.
"""
import os
import tempfile
import asyncio
from contextlib import asynccontextmanager

from fastapi import FastAPI, File, Form, HTTPException, UploadFile
from fastapi.responses import JSONResponse
from shazamio import Shazam


@asynccontextmanager
async def lifespan(app: FastAPI):
    yield
    # cleanup if needed


app = FastAPI(title="Shazamio Recognition", lifespan=lifespan)


@app.get("/health")
async def health():
    return {"status": "ok"}


def _safe_get(obj, *keys, default=""):
    for key in keys:
        if isinstance(obj, dict) and key in obj:
            obj = obj[key]
        else:
            return default
    return obj if obj is not None else default


@app.post("/recognize")
async def recognize(file: UploadFile = File(...)):
    """
    Recognize song from uploaded audio file (multipart form field "file").
    Returns JSON: title, artist, album, duration, year, source.
    """
    suffix = os.path.splitext(file.filename or "")[1] or ".mp3"
    fd, path = tempfile.mkstemp(suffix=suffix)
    os.close(fd)
    try:
        with open(path, "wb") as f:
            while chunk := await file.read(65536):
                f.write(chunk)
        shazam = Shazam()
        out = await shazam.recognize(path)
        if not out or "track" not in out:
            raise HTTPException(status_code=404, detail="No match found")
        track = out["track"]
        title = _safe_get(track, "title") or ""
        subtitle = _safe_get(track, "subtitle") or ""
        sections = track.get("sections") or []
        album = ""
        if sections and isinstance(sections[0], dict):
            meta = (sections[0].get("metadata") or [{}])
            if meta and isinstance(meta[0], dict):
                album = meta[0].get("text") or ""
        return JSONResponse(
            status_code=200,
            content={
                "title": title,
                "artist": subtitle,
                "album": album,
                "duration": 0,
                "year": 0,
                "source": "shazamio",
            },
        )
    except HTTPException:
        raise
    except Exception as e:
        raise HTTPException(status_code=500, detail=str(e))
    finally:
        if os.path.isfile(path):
            try:
                os.unlink(path)
            except OSError:
                pass


if __name__ == "__main__":
    import uvicorn
    uvicorn.run(app, host="0.0.0.0", port=int(os.environ.get("PORT", "8000")))
