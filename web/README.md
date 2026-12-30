# MediaDrop — MP4 / MP3 影片音訊下載工具

基於 `yt-dlp`、`ffmpeg` 與 `FastAPI` 打造的本機網頁與命令列影音下載工具，支援 **YouTube**、**Bilibili**、Vimeo、SoundCloud 等多數公開無 DRM 保護的影音連結。

## 功能特色

- **多平台支援**：貼上 YouTube、Bilibili 等網址即可自動識別並解析影片資訊。
- **MP4 影片下載**：自動偵測可用解析度（最高 4K / 1080p / 720p / 480p 等），並透過 `ffmpeg` 無損合併影音軌。
- **MP3 音訊轉檔**：支援 320 / 256 / 192 / 128 kbps 音質，自動寫入音訊中繼資料。
- **即時進度與一鍵儲存**：背景下載搭配即時進度條、速度與剩餘時間，完成後自動觸發瀏覽器下載並保留完整中文檔名。
- **支援命令列模式**：附帶 `cli.py`，方便直接於終端機批次或快速下載。

## 安裝與啟動（在本機電腦執行）

### 1. 前置需求

- Python 3.10+
- `ffmpeg`
  - **macOS**：`brew install ffmpeg`
  - **Ubuntu / Debian**：`sudo apt install ffmpeg`
  - **Windows**：`winget install Gyan.FFmpeg`

### 2. 安裝相依套件並啟動網頁介面

```bash
# macOS / Linux 可直接執行啟動腳本
chmod +x start.sh
./start.sh
```

或手動安裝啟動（Windows / macOS / Linux 皆適用）：

```bash
python3 -m venv .venv
# macOS / Linux:
source .venv/bin/activate
# Windows (PowerShell):
# .venv\Scripts\Activate.ps1

pip install -r requirements.txt
uvicorn app:app --host 127.0.0.1 --port 8000
```

啟動後以瀏覽器開啟 `http://127.0.0.1:8000`。

## 命令列用法 (`cli.py`)

```bash
# 下載最佳畫質 MP4
python cli.py "https://www.youtube.com/watch?v=..."

# 下載 1080p MP4
python cli.py "https://www.bilibili.com/video/BV..." -f mp4 -q 1080

# 下載 320kbps MP3
python cli.py "https://www.youtube.com/watch?v=..." -f mp3 -q 320
```

## 注意事項

- 僅支援公開且無 DRM 加密保護的影音內容；請尊重創作者著作權與各網站服務條款。
- 若來源網站更新解析規則導致失敗，執行 `pip install -U yt-dlp` 更新即可。
