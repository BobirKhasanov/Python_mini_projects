FROM golang:1.24-alpine AS builder
ENV GOCACHE=/root/.cache/go-build
RUN apk add --no-cache \
        --repository="https://dl-cdn.alpinelinux.org/alpine/edge/main" \
        --repository="https://dl-cdn.alpinelinux.org/alpine/edge/community" \
        build-base \
        libheif-dev
WORKDIR /app
RUN go install github.com/sqlc-dev/sqlc/cmd/sqlc@v1.30.0
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN sqlc generate
RUN CGO_ENABLED=1 go build \
        -ldflags="-s -w" \
        -o govd ./cmd/main.go

FROM alpine:3.22 AS runtime
WORKDIR /app
RUN apk add --no-cache \
        --repository="https://dl-cdn.alpinelinux.org/alpine/edge/main" \
        --repository="https://dl-cdn.alpinelinux.org/alpine/edge/community" \
        ffmpeg \
        libheif \
        python3 \
        py3-pip \
        nodejs \
        curl \
        ca-certificates \
        tzdata \
    && curl -L https://github.com/yt-dlp/yt-dlp/releases/latest/download/yt-dlp \
        -o /usr/local/bin/yt-dlp \
    && chmod +x /usr/local/bin/yt-dlp \
    && pip install -U bgutil-ytdlp-pot-provider --break-system-packages \
    && pip show bgutil-ytdlp-pot-provider \
    && yt-dlp --version
COPY --from=builder /app/govd ./govd
ENV PATH="/app:${PATH}"
ENTRYPOINT ["./govd"]
