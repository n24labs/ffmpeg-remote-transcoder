#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/.."

BASE_URL_PATH="${BASE_URL_PATH:-/}"
OUT_DIR="${OUT_DIR:-dist}"
APP="transcoder"
LDFLAGS="-s -w -X main.baseURLPath=${BASE_URL_PATH}"

echo "==> Building frontend"
(cd web && pnpm install --frozen-lockfile && pnpm run build)

mkdir -p "$OUT_DIR"

if [[ "${1:-}" == "--all" ]]; then
  echo "==> Building binaries for windows/linux/macos (base_url_path=${BASE_URL_PATH})"
  GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "$LDFLAGS" -o "${OUT_DIR}/${APP}-windows-amd64.exe" .
  GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "$LDFLAGS" -o "${OUT_DIR}/${APP}-linux-amd64" .
  GOOS=darwin GOARCH=amd64 go build -trimpath -ldflags "$LDFLAGS" -o "${OUT_DIR}/${APP}-darwin-amd64" .
  GOOS=darwin GOARCH=arm64 go build -trimpath -ldflags "$LDFLAGS" -o "${OUT_DIR}/${APP}-darwin-arm64" .
else
  ext=""
  if [[ "$(go env GOOS)" == "windows" ]]; then ext=".exe"; fi
  echo "==> Building ${OUT_DIR}/${APP}${ext} (base_url_path=${BASE_URL_PATH})"
  go build -trimpath -ldflags "$LDFLAGS" -o "${OUT_DIR}/${APP}${ext}" .
fi

echo "Done."
