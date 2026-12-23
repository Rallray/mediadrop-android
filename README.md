# MediaDrop Android (獨立 APK 版)

獨立運行的 Android 影片 / 音訊下載器，內建 Python、`yt-dlp`、`QuickJS` 與 `FFmpeg 7.1.1`，**完全不需要 Termux**，支援 YouTube、Bilibili 等公開無 DRM 保護的影音連結下載為 MP4 或 MP3。

## 直接下載安裝 APK

- **Android 獨立安裝檔（點連結直接下載）**：[下載 MediaDrop-arm64.apk (57 MB)](https://github.com/Rallray/mediadrop-android/raw/main/releases/MediaDrop-arm64.apk)
- **iPhone (a-Shell) / 電腦版打包**：[下載 mediadrop-mobile.zip](https://github.com/Rallray/mediadrop-android/raw/main/releases/mediadrop-mobile.zip)

## 主要功能

- **完全獨立運作**：不影響 Termux 與其他手機工具。
- **支援系統分享選單**：在 YouTube / Bilibili App 點「分享 → MediaDrop」自動帶入網址（自動擷取中文分享文字中的連結）。
- **MP4 影片 / MP3 音訊**：MP4 支援最佳 / 1080p / 720p / 480p；MP3 支援 320 / 192 / 128 kbps。
- **直接存至公開下載資料夾**：檔案會自動存到手機「下載 / MediaDrop」並立即可在相簿或音樂播放器看到。
- **App 內一鍵更新引擎**：右上角「更新引擎」可更新內建 `yt-dlp`。

## 自行編譯

```bash
gradle assembleRelease
```

編譯產物位於 `app/build/outputs/apk/release/app-release.apk`。
