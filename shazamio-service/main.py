"""
Shazamio recognition service for the Go bot.
Accepts POST /recognize with multipart audio file, returns { "artist", "title" }.
"""
import asyncio
import os
import tempfile
from contextlib import asynccontextmanager

from fastapi import FastAPI, File, HTTPException, UploadFile
from shazamio import Shazam

shazam = Shazam()


@asynccontextmanager
async def lifespan(app: FastAPI):
    yield
    # cleanup if needed
    pass


app = FastAPI(title="Shazamio Recognition", lifespan=lifespan)


@app.post("/recognize")
async def recognize(audio: UploadFile = File(...)):
    """Recognize song from uploaded audio file. Accepts WAV, MP3, etc."""
    if not audio.filename:
        raise HTTPException(status_code=400, detail="Missing filename")
    suffix = os.path.splitext(audio.filename)[1] or ".wav"
    fd, path = tempfile.mkstemp(suffix=suffix)
    try:
        os.close(fd)
        content = await audio.read()
        with open(path, "wb") as f:
            f.write(content)
        result = await shazam.recognize(path)
        if not result or "track" not in result:
            raise HTTPException(status_code=404, detail="No song recognized")
        track = result["track"]
        title = (track.get("title") or "").strip()
        # Shazam uses "subtitle" for artist
        artist = (track.get("subtitle") or "").strip()
        if not title and not artist:
            raise HTTPException(status_code=404, detail="No song metadata in result")
        return {"artist": artist, "title": title}
    except HTTPException:
        raise
    except Exception as e:
        raise HTTPException(status_code=500, detail=str(e))
    finally:
        try:
            os.unlink(path)
        except OSError:
            pass


@app.get("/health")
async def health():
    return {"status": "ok"}


if __name__ == "__main__":
    import uvicorn
    port = int(os.environ.get("PORT", "8765"))
    uvicorn.run(app, host="0.0.0.0", port=port)
