# MediaDrop — Windows / Android / iOS 影片 MP4・音訊 MP3 下載工具

支援 **YouTube**、**Bilibili**、Vimeo、SoundCloud 等公開無 DRM 保護影音連結的 MP4 / MP3 下載工具，包含：
- **Windows 獨立執行檔（`MediaDrop.exe`）**：單檔免安裝，雙擊即用，可自由傳給別人。
- **Android 獨立 App（`MediaDrop-arm64.apk`）**：內建 Python、`yt-dlp`、`QuickJS` 與 `FFmpeg 7.1.1`，完全不需要 Termux。
- **iPhone (a-Shell) / 電腦版網頁與命令列（`mediadrop-mobile.zip` / `web/`）**。

---

## 直接下載安裝

- **Windows 獨立執行檔（約 6.8 MB，可直接傳給別人）**：[下載 MediaDrop.exe](https://github.com/Rallray/mediadrop-android/raw/main/releases/MediaDrop.exe)
- **Android 獨立安裝檔（57 MB）**：[下載 MediaDrop-arm64.apk](https://github.com/Rallray/mediadrop-android/raw/main/releases/MediaDrop-arm64.apk)
- **iPhone (a-Shell) / 電腦版打包**：[下載 mediadrop-mobile.zip](https://github.com/Rallray/mediadrop-android/raw/main/releases/mediadrop-mobile.zip)

---

## Windows 獨立版使用方式（`MediaDrop.exe`）

1. 下載 **`MediaDrop.exe`** 並直接雙擊執行（免安裝 Python、免裝其他套件）。
2. 若 Windows 顯示「**Windows 已保護您的電腦**（SmartScreen）」提示（因未購買商業數位簽章），請點選「**其他資訊**」→「**仍要執行**」。
3. 啟動後會自動開啟瀏覽器操作介面（僅監聽本機 `127.0.0.1`，不會跳防火牆提示）。
4. **首次啟動**會自動下載最新必要元件（`yt-dlp.exe`、`qjs.exe`、`ffmpeg.exe`、`ffprobe.exe`）至 `%LOCALAPPDATA%\MediaDrop\bin\`，介面會顯示下載進度；之後啟動皆秒開。
5. 下載完成的 MP4 / MP3 會自動存入 **`下載\MediaDrop`** 資料夾，可點擊介面中的「**開啟下載資料夾**」直接檢視。
6. 若未來來源網站改版，點擊右上角「**更新引擎**」即可在介面內直接更新 `yt-dlp`。

> 註：使用期間請保持彈出的黑色終端視窗開啟；關閉視窗即可完全結束程式。

---

## Android 獨立版特色（`MediaDrop-arm64.apk`）

- **完全獨立運作**：不影響 Termux 與其他手機工具。
- **支援系統分享選單**：在 YouTube / Bilibili App 點「分享 → MediaDrop」自動帶入網址（自動擷取中文分享文字中的連結）。
- **MP4 影片 / MP3 音訊**：MP4 支援最佳 / 1080p / 720p / 480p；MP3 支援 320 / 192 / 128 kbps。
- **直接存至公開下載資料夾**：檔案會自動存到手機「下載 / MediaDrop」並立即可在相簿或音樂播放器看到。
- **App 內一鍵更新引擎**：右上角「更新引擎」可更新內建 `yt-dlp`。

---

## 專案目錄結構

- `windows/`：純 Go 1.24 零相依 Windows 桌面版原始碼（`//go:embed` 內嵌前端網頁）與 `build.sh` 交叉編譯腳本。
- `web/`：Python（FastAPI + 零相依 `mobile_server.py` + `cli.py` + `static/` PWA 前端）與 Android Termux / iOS a-Shell 腳本。
- `app/`：Android Kotlin 原生 App 原始碼（Gradle + `youtubedl-android`）。
- `releases/`：已編譯完成的可直接下載檔案（`MediaDrop.exe`、`MediaDrop-arm64.apk`、`mediadrop-mobile.zip`）。

---

## 本機同步 (Git)

```bash
# 首次取得完整專案
git clone https://github.com/Rallray/mediadrop-android.git

# 之後更新至最新版本
git pull origin main
```

---

## 自行編譯

### Windows `.exe`（需 Go 1.24+）
```bash
bash windows/build.sh
```
產物位於 `releases/MediaDrop.exe`。

### Android `.apk`（需 JDK 17+ / Android SDK / Gradle）
```bash
gradle assembleRelease
```
產物位於 `app/build/outputs/apk/release/app-release.apk`。

---

> 僅支援公開且無 DRM 加密保護的影音內容，請尊重創作者版權與各平台使用條款。
