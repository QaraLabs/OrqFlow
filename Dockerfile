# syntax=docker/dockerfile:1.7

FROM golang:1.26.1-bookworm AS build
WORKDIR /src

ENV CGO_ENABLED=0 \
    GOOS=linux \
    GOARCH=amd64

COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    go mod download

COPY cmd ./cmd
COPY apps ./apps
COPY packages ./packages
COPY .env.example ./

RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    go build -trimpath -ldflags="-s -w" -o /out/orqflow ./cmd/orqflow

FROM debian:bookworm-slim
WORKDIR /app

RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates \
    && rm -rf /var/lib/apt/lists/*

COPY --from=build /out/orqflow /usr/local/bin/orqflow
COPY .env.example ./
COPY apps/backend/db/migrations ./apps/backend/db/migrations

EXPOSE 17400 17401

ENTRYPOINT ["/usr/local/bin/orqflow", "serve"]
