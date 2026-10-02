# syntax=docker/dockerfile:1.7

FROM --platform=$BUILDPLATFORM docker.io/library/node:24-bookworm AS web-build
WORKDIR /src

ENV COREPACK_ENABLE_DOWNLOAD_PROMPT=0

COPY .npmrc package.json pnpm-lock.yaml pnpm-workspace.yaml ./
COPY apps/web/package.json ./apps/web/package.json
RUN npm install -g pnpm@11.0.0 \
    && pnpm install --frozen-lockfile --ignore-scripts

COPY apps/web ./apps/web
RUN pnpm --filter @orqflow/web build

FROM --platform=$BUILDPLATFORM docker.io/library/golang:1.26.7-bookworm AS build
WORKDIR /src

ARG TARGETOS
ARG TARGETARCH

ENV CGO_ENABLED=0 \
    GOOS=${TARGETOS} \
    GOARCH=${TARGETARCH}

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

FROM docker.io/library/debian:bookworm-slim
WORKDIR /app

COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build /out/orqflow /usr/local/bin/orqflow
COPY .env.example ./
COPY apps/backend/db/migrations ./apps/backend/db/migrations
COPY --from=web-build /src/apps/web/dist ./apps/web/dist

EXPOSE 17400 17401 17402

ENTRYPOINT ["/usr/local/bin/orqflow"]
CMD ["serve"]
