#!/bin/sh
set -e

# MediaDrop iPhone / iPad (a-Shell / a-Shell mini) 安裝腳本
# 執行環境：App Store 免費下載的「a-Shell」或「a-Shell mini」

echo "==> [1/3] 安裝 / 更新 yt-dlp（純 Python，免編譯）..."
pip install --upgrade yt-dlp

echo "==> [2/3] 建立 iPhone「檔案」App 可直接存取的下載資料夾..."
mkdir -p "$HOME/Documents/MediaDrop"

echo "==> [3/3] 檢查執行環境..."
python3 -c "import yt_dlp; print('yt-dlp 版本:', yt_dlp.version.__version__)"
ffmpeg -version 2>/dev/null | head -n 1 || echo "提示：若需 MP3 轉檔，請使用完整版 a-Shell（內建 ffmpeg）。"

echo ""
echo "================================================"
echo "  MediaDrop iOS 單機版設定完成！"
echo "  下載資料夾：iPhone「檔案」App -> 我的 iPhone -> a-Shell -> MediaDrop"
echo ""
echo "  用法 1（搭配 iOS 捷徑從 YouTube/Bilibili 分享直接下載）："
echo "    詳見 mobile/MOBILE_GUIDE.md 的 3 步驟捷徑設定"
echo ""
echo "  用法 2（在 iPhone 開啟手機網頁介面）："
echo "    在 a-Shell 執行：python3 mobile_server.py"
echo "    再用 Safari 開啟：http://127.0.0.1:8000"
echo "================================================"
