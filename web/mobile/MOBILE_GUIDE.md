# MediaDrop 手機純單機使用指南（iPhone & Android 皆免電腦、免雲端）

這份指南教你如何把 **MediaDrop** 直接裝進 **Android** 和 **iPhone / iPad**，完全在手機本機完成 YouTube、Bilibili 等影片的 **MP4 / MP3** 解析與轉檔。

> 本工具專門設計了零第三方編譯套件的輕量伺服器 **`mobile_server.py`**（僅需 Python 內建函式庫 + `yt-dlp`），因此在手機環境安裝快速且不報錯。

---

## 一、Android 手機單機版（透過 Termux）

### 步驟 1：安裝 Termux
請從 **F-Droid** 或 **GitHub Releases** 下載最新版 **Termux**（Google Play 商店上的舊版已停止維護，請勿使用）。

### 步驟 2：將本專案複製到手機並一鍵安裝
把 `media-downloader` 資料夾（或 `mediadrop-mobile.zip` 解壓後）放到手機內部儲存空間（例如 `Download/media-downloader`），打開 Termux 執行：

```bash
termux-setup-storage
cp -r /sdcard/Download/media-downloader ~/media-downloader
cd ~/media-downloader
bash mobile/android/install_termux.sh
```

安裝腳本會自動完成：
- 安裝 `python`、`ffmpeg`、`yt-dlp`
- 設定 **YouTube / Bilibili「分享 → Termux」** 快速選單
- 建立 `mediadrop` 一鍵啟動手機網頁介面指令
- 設定檔案自動存入 **`/sdcard/Download/MediaDrop`**（下載後立即出現在相簿與音樂播放器！）

### 步驟 3：兩種超順手用法
1. **在 YouTube / Bilibili App 直接分享下載（最推薦）**：
   - 在影片頁面點 **「分享」→ 選擇「Termux」**
   - 畫面自動跳出選單：`1) MP4 最佳`、`2) MP4 1080p`、`3) MP4 720p`、`4) MP3 320k`、`5) MP3 192k`、`6) 開啟網頁介面`
   - 選完自動下載並存到手機「下載/MediaDrop」。
2. **用手機網頁 App 介面（PWA）**：
   - 打開 Termux 輸入 `mediadrop`，Chrome 會自動開啟 `http://127.0.0.1:8000`
   - 點 Chrome 右上角選單 → **「加到主畫面」**，之後就像原生 App 一樣操作。

---

## 二、iPhone / iPad 單機版（透過免費 App「a-Shell」+ iOS 捷徑）

iOS 系統不允許 App Store 上架一般影片下載器，但可以透過開源免費的官方 App Store 工具 **a-Shell**（內建 Python 3 與 `ffmpeg`）在本機執行完整下載轉檔。

### 步驟 1：安裝 a-Shell
到 iPhone **App Store** 搜尋並下載免費的 **`a-Shell`**（建議完整版，內建 `ffmpeg` 才能轉 MP3 與合併 1080p/4K MP4）。

### 步驟 2：放入檔案並初始化
1. 把 `media-downloader` 資料夾放到 iPhone **「檔案」App → 我的 iPhone → a-Shell** 裡面。
2. 打開 **a-Shell**，輸入以下兩行指令（只需執行一次）：

```sh
cd ~/Documents/media-downloader
sh mobile/ios/install_ashell.sh
```

### 步驟 3：兩種使用方式

#### 方式 A：搭配 iOS「捷徑」— 在 YouTube / Bilibili 點「分享」直接下載（最推薦）
打開 iPhone 內建的 **「捷徑 (Shortcuts)」** App，點右上角 **「+」** 新增捷徑，命名為 **`MediaDrop 下載`**：

1. 點底部 `ⓘ`（詳細資訊）→ 開啟 **「在分享表單中顯示」**，接收類型勾選 **URL** 與 **文字**。
2. 加入動作 **「從選單中選擇」**，設定兩個選項：
   - `MP4 影片 (1080p)`
   - `MP3 音訊 (320kbps)`
3. 在 **`MP4 影片 (1080p)`** 下方加入 a-Shell 的 **「Execute Command」** 動作：
   ```
   python3 ~/Documents/media-downloader/mobile/ios/ios_shortcut_dl.py "捷徑輸入" mp4 1080
   ```
   （把 `"捷徑輸入"` 換成捷徑變數「捷徑輸入」）
4. 在 **`MP3 音訊 (320kbps)`** 下方加入 a-Shell 的 **「Execute Command」** 動作：
   ```
   python3 ~/Documents/media-downloader/mobile/ios/ios_shortcut_dl.py "捷徑輸入" mp3 320
   ```
5. （選用）在最後加入「顯示通知」：`下載完成，已存入檔案 App → a-Shell → MediaDrop`。

設定完成後，在 **YouTube** 或 **Bilibili** App 點 **「分享」→「MediaDrop 下載」**，就能直接選 MP4 或 MP3 下載，檔案會直接出現在 iPhone **「檔案」App → 我的 iPhone → a-Shell → MediaDrop**（影片也可點開左下角分享鍵「儲存影片」存入相簿！）。

#### 方式 B：用 Safari 開啟手機網頁介面
在 **a-Shell** 執行：
```sh
cd ~/Documents/media-downloader
python3 mobile_server.py
```
再切到 Safari 開啟 `http://127.0.0.1:8000`（點分享鍵 →「加入主畫面」即可像 App 般使用，並支援自動存檔至 `我的 iPhone → a-Shell → MediaDrop`）。

---

## 日後更新解析引擎

若 YouTube 或 Bilibili 改版造成無法解析，只需在 Termux 或 a-Shell 執行一行指令更新即可：

```sh
pip install -U yt-dlp
```
