#!/usr/bin/env bash
set -euo pipefail

DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$DIR"

if [ ! -d ".venv" ]; then
  echo "建立 Python 虛擬環境..."
  python3 -m venv .venv
  .venv/bin/pip install --upgrade pip
  .venv/bin/pip install -r requirements.txt
fi

PORT="${PORT:-8000}"
echo "啟動 MediaDrop 伺服器：http://127.0.0.1:${PORT}"
exec .venv/bin/uvicorn app:app --host 127.0.0.1 --port "$PORT"
