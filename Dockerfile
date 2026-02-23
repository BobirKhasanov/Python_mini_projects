FROM golang:1.25-alpine AS builder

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
        py3-setuptools \
        curl \
        tzdata \
        nodejs \
        npm \
        git

# Install yt-dlp as standalone binary (recommended for Alpine)
RUN curl -L https://github.com/yt-dlp/yt-dlp/releases/latest/download/yt-dlp -o /usr/local/bin/yt-dlp && \
    chmod a+rx /usr/local/bin/yt-dlp && \
    yt-dlp --version

# Shazam: Node + node-shazam-api for known-good signature (NODE_PATH set so require() finds it)
COPY shazam-node/package.json /app/node_shazam/
RUN cd /app/node_shazam && npm install && \
    cd node_modules/node-shazam-api && npm install && npm run build
ENV NODE_PATH=/app/node_shazam/node_modules

COPY --from=builder /app/govd ./govd

ENTRYPOINT ["./govd"]