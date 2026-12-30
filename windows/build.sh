#!/usr/bin/env bash
set -euo pipefail

DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$DIR"

if [ -d "../web/static" ]; then
  rm -rf static
  cp -r ../web/static static
fi

echo "==> 執行 Go 單元測試..."
go test -v ./...

echo "==> 交叉編譯 Windows x64 獨立執行檔..."
mkdir -p ../releases
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o ../releases/MediaDrop.exe .
ls -lh ../releases/MediaDrop.exe
