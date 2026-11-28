# Image officielle Playwright : contient déjà Chromium et ses bibliothèques système.
FROM mcr.microsoft.com/playwright/python:v1.65.2-noble

LABEL org.opencontainers.image.source="https://github.com/Kamegrazi56/Bogam"

WORKDIR /app
COPY requirements.txt .
RUN pip install --no-cache-dir -r requirements.txt

COPY bogam ./bogam

# /data = réglages, identifiants et session. À garder dans un volume (Bogam-data).
ENV BOGAM_DATA_DIR=/data
VOLUME ["/data"]
EXPOSE 1020

CMD ["python", "-m", "uvicorn", "bogam.app:app", "--host", "0.0.0.0", "--port", "1020"]
