#!/data/data/com.termux/files/usr/bin/bash
set -euo pipefail

# MediaDrop Android Termux 一鍵安裝腳本
# 執行前請確認 Termux 是從 F-Droid 或 GitHub 官方版安裝

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_DIR="$(cd "$SCRIPT_DIR/../.." && pwd)"
SAVE_DIR="/sdcard/Download/MediaDrop"

echo "==> [1/5] 申請手機儲存空間權限（請點選「允許」）..."
termux-setup-storage || true
sleep 2

echo "==> [2/5] 更新並安裝 Python 與 ffmpeg..."
pkg update -y
pkg install -y python ffmpeg

echo "==> [3/5] 安裝最新版 yt-dlp..."
pip install --upgrade pip yt-dlp

echo "==> [4/5] 安裝 YouTube / Bilibili「分享 -> Termux」快速下載選單..."
mkdir -p "$HOME/bin" "$SAVE_DIR"
cp "$SCRIPT_DIR/termux-url-opener" "$HOME/bin/termux-url-opener"
chmod +x "$HOME/bin/termux-url-opener"

# 記錄專案路徑供 termux-url-opener 與 mediadrop 指令使用
echo "$PROJECT_DIR" > "$HOME/.mediadrop_dir"

echo "==> [5/5] 建立 mediadrop 快速啟動指令..."
cat > "$PREFIX/bin/mediadrop" <<EOF
#!/data/data/com.termux/files/usr/bin/bash
PROJECT_DIR="\$(cat "\$HOME/.mediadrop_dir" 2>/dev/null || echo "$PROJECT_DIR")"
PORT="\${PORT:-8000}"
SAVE_DIR="\${MEDIADROP_SAVE_DIR:-$SAVE_DIR}"
mkdir -p "\$SAVE_DIR"

# 1.5 秒後自動開啟手機瀏覽器
(sleep 1.5 && termux-open-url "http://127.0.0.1:\${PORT}" 2>/dev/null || true) &
exec python "\$PROJECT_DIR/mobile_server.py" --host 127.0.0.1 --port "\$PORT" --save-dir "\$SAVE_DIR"
EOF
chmod +x "$PREFIX/bin/mediadrop"

echo ""
echo "================================================"
echo "  MediaDrop Android 單機版安裝完成！"
echo "  下載檔案會自動儲存到：手機「下載/MediaDrop」"
echo ""
echo "  用法 1（最方便）："
echo "    在 YouTube / Bilibili App 點「分享 -> Termux」"
echo "    即可直接選 MP4 或 MP3 下載！"
echo ""
echo "  用法 2（手機網頁介面）："
echo "    在 Termux 輸入：mediadrop"
echo "    瀏覽器會自動開啟操作介面，可加到主畫面。"
echo "================================================"
