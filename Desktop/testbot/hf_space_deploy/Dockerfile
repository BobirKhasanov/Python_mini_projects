# Hugging Face Space: Telegram bot (media download + Shazam) + health server on 7860
FROM python:3.12-slim

RUN apt-get update && apt-get install -y --no-install-recommends ffmpeg \
    && rm -rf /var/lib/apt/lists/*

RUN useradd -m -u 1000 user
USER user
ENV PATH="/home/user/.local/bin:$PATH"

WORKDIR /app
COPY --chown=user requirements.txt .
RUN pip install --no-cache-dir --user -r requirements.txt
COPY --chown=user bot.py config.py downloader.py shazam_recognition.py run_space.py ./

ENV DOWNLOADS_DIR=/home/user/downloads
RUN mkdir -p /home/user/downloads

EXPOSE 7860
CMD ["python", "run_space.py"]
