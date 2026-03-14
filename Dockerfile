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
        tzdata

# Install yt-dlp to /app so it can self-update (yt-dlp -U) at container start
RUN curl -L https://github.com/yt-dlp/yt-dlp/releases/latest/download/yt-dlp -o /app/yt-dlp && \
    chmod a+rx /app/yt-dlp

COPY --from=builder /app/govd ./govd

ENV PATH="/app:${PATH}"

ENTRYPOINT ["./govd"]