FROM golang:1.25-alpine AS builder

ENV GOCACHE=/root/.cache/go-build

RUN apk add --no-cache \
        --repository="https://dl-cdn.alpinelinux.org/alpine/edge/main" \
        --repository="https://dl-cdn.alpinelinux.org/alpine/edge/community" \
        "build-base=0.5-r3" \
        "libheif-dev=1.20.2-r1"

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
        "ffmpeg=8.0.1-r0" \
        "libheif=1.20.2-r1" \
        "python3=3.13.1-r0" \
        "py3-pip" \
        "py3-setuptools"

# Install yt-dlp
RUN pip3 install --no-cache-dir yt-dlp

COPY --from=builder /app/govd ./govd

ENTRYPOINT ["./govd"]