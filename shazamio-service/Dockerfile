# Shazamio recognition service for Railway (or any Docker host)
FROM python:3.12-slim

WORKDIR /app

COPY requirements.txt .
RUN pip install --no-cache-dir -r requirements.txt
COPY main.py .

# Railway injects PORT at runtime
ENV PORT=8765
EXPOSE 8765

# Use shell so Railway's PORT is expanded at runtime
CMD sh -c 'uvicorn main:app --host 0.0.0.0 --port ${PORT:-8765}'
