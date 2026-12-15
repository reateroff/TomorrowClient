#!/usr/bin/env bash
set -euo pipefail

cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.."
(
  cd frontend
  bun install --frozen-lockfile
  bun --bun run build
)

arch=$(go env GOARCH)
build_tags=production,webkit2_41
CGO_ENABLED=1 GOOS=linux go build -trimpath -tags "$build_tags" -ldflags="-s -w" \
  -o "build/bin/TomorrowClient-linux-$arch" .
