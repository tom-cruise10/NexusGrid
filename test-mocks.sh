#!/usr/bin/env bash
set -euo pipefail

root=$(cd -- "$(dirname -- "$0")" && pwd)

docker buildx build --progress=plain --output=type=cacheonly -f - "$root/grid" <<'DOCKERFILE'
FROM golang:1.27.5
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN --network=none go test -count=1 ./...
DOCKERFILE

docker buildx build --progress=plain --output=type=cacheonly -f - "$root/ui" <<'DOCKERFILE'
FROM golang:1.27.5
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY *.go ./
COPY healthcheck/ ./healthcheck/
COPY selenoid/ ./selenoid/
RUN mkdir -p ui/build && printf 'Nexus Grid mock UI\n' > ui/build/index.html && go run github.com/rakyll/statik -src=./ui/build
RUN --network=none go test -count=1 ./...
DOCKERFILE

docker run --rm --network none -v "$root/browser-mcp-gateway:/src:ro" -w /src \
    node:22-alpine node --test server.test.mjs
