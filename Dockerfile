# syntax=docker/dockerfile:1
# ── Builder ───────────────────────────────────────────────────────────────────
FROM golang:1.24-bookworm AS builder

WORKDIR /build
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN --mount=type=cache,target=/root/.cache/go-build \
    mkdir /out \
    && CGO_ENABLED=0 go build -o /out/agt-configure ./cmd/agt-configure \
    && CGO_ENABLED=0 go build -o /out/agt-server    ./cmd/agt-server \
    && CGO_ENABLED=0 go build -o /out/agt-control   ./cmd/agt-control

# ── Runtime ───────────────────────────────────────────────────────────────────
FROM debian:bookworm-slim

RUN apt-get update \
    && apt-get install -y --no-install-recommends \
       ca-certificates \
       rsync \
       logrotate \
    && rm -rf /var/lib/apt/lists/*

RUN printf '/log/agt-server.log {\n    hourly\n    rotate 24\n    compress\n    missingok\n    notifempty\n    copytruncate\n}\n' > /etc/logrotate.d/agt-server

COPY --from=builder /out/agt-configure /usr/local/bin/
COPY --from=builder /out/agt-server    /usr/local/bin/
COPY --from=builder /out/agt-control   /usr/local/bin/
