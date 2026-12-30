package main

import (
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

const (
	ytDlpDownloadURL   = "https://github.com/yt-dlp/yt-dlp/releases/latest/download/yt-dlp.exe"
	qjsDownloadURL     = "https://github.com/quickjs-ng/quickjs/releases/latest/download/qjs-windows-x86_64.exe"
	ffmpegDownloadURL  = "https://github.com/eugeneware/ffmpeg-static/releases/download/b6.1.1/ffmpeg-win32-x64.gz"
	ffprobeDownloadURL = "https://github.com/eugeneware/ffmpeg-static/releases/download/b6.1.1/ffprobe-win32-x64.gz"
)

type EngineSnapshot struct {
	State           string  `json:"engine_state"`
	Message         string  `json:"engine_message"`
	Percent         float64 `json:"engine_percent"`
	YtDlpPath       string  `json:"-"`
	YtDlpVersion    string  `json:"yt_dlp_version"`
	FFmpegPath      string  `json:"ffmpeg_path"`
	FFmpegAvailable bool    `json:"ffmpeg_available"`
	FFprobePath     string  `json:"-"`
	QjsPath         string  `json:"-"`
	JSRuntime       string  `json:"js_runtime"`
	BinDir          string  `json:"-"`
	DownloadsDir    string  `json:"auto_save_dir"`
	WorkDir         string  `json:"-"`
}

type EngineManager struct {
	mu           sync.RWMutex
	exeDir       string
	binDir       string
	downloadsDir string
	workDir      string
	noBootstrap  bool
	qjsAttempted bool
	updating     bool

	state        string
	message      string
	percent      float64
	ytDlpPath    string
	ytDlpVersion string
	ffmpegPath   string
	ffprobePath  string
	qjsPath      string
}

func NewEngineManager(binDirOverride, downloadsDirOverride string, noBootstrap bool) (*EngineManager, error) {
	exePath, err := os.Executable()
	exeDir := "."
	if err == nil {
		exeDir = filepath.Dir(exePath)
	}

	binDir := strings.TrimSpace(binDirOverride)
	if binDir == "" {
		if cacheDir, err := os.UserCacheDir(); err == nil && cacheDir != "" {
			binDir = filepath.Join(cacheDir, "MediaDrop", "bin")
		} else {
			binDir = filepath.Join(exeDir, "bin")
		}
	}

	downloadsDir := strings.TrimSpace(downloadsDirOverride)
	if downloadsDir == "" {
		if homeDir, err := os.UserHomeDir(); err == nil && homeDir != "" {
			downloadsDir = filepath.Join(homeDir, "Downloads", "MediaDrop")
		} else {
			downloadsDir = filepath.Join(exeDir, "MediaDrop-Downloads")
		}
	}

	workDir := filepath.Join(os.TempDir(), "mediadrop-work")
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		return nil, fmt.Errorf("無法建立暫存目錄: %w", err)
	}

	return &EngineManager{
		exeDir:       exeDir,
		binDir:       binDir,
		downloadsDir: downloadsDir,
		workDir:      workDir,
		noBootstrap:  noBootstrap,
		state:        "downloading",
		message:      "正在檢查元件...",
		percent:      0,
	}, nil
}

func setEnvVar(env []string, key, value string) []string {
	out := make([]string, 0, len(env)+1)
	replaced := false
	for _, entry := range env {
		idx := strings.IndexByte(entry, '=')
		if idx > 0 && strings.EqualFold(entry[:idx], key) {
			if !replaced {
				out = append(out, key+"="+value)
				replaced = true
			}
			continue
		}
		out = append(out, entry)
	}
	if !replaced {
		out = append(out, key+"="+value)
	}
	return out
}

func prependPathEnv(env []string, dir string) []string {
	if strings.TrimSpace(dir) == "" {
		return env
	}
	sep := string(os.PathListSeparator)
	out := make([]string, 0, len(env)+1)
	found := false
	for _, entry := range env {
		idx := strings.IndexByte(entry, '=')
		if idx > 0 && strings.EqualFold(entry[:idx], "PATH") {
			key := entry[:idx]
			val := entry[idx+1:]
			if val == "" {
				out = append(out, key+"="+dir)
			} else if !strings.Contains(strings.ToLower(val), strings.ToLower(dir)) {
				out = append(out, key+"="+dir+sep+val)
			} else {
				out = append(out, entry)
			}
			found = true
			continue
		}
		out = append(out, entry)
	}
	if !found {
		out = append(out, "PATH="+dir)
	}
	return out
}

func (m *EngineManager) BuildCmdEnv() []string {
	env := os.Environ()
	env = prependPathEnv(env, m.binDir)
	exeBin := filepath.Join(m.exeDir, "bin")
	if info, err := os.Stat(exeBin); err == nil && info.IsDir() {
		env = prependPathEnv(env, exeBin)
	}
	env = setEnvVar(env, "PYTHONUTF8", "1")
	env = setEnvVar(env, "PYTHONIOENCODING", "utf-8")
	return env
}

func (m *EngineManager) findTool(baseName string) string {
	fileName := baseName + exeSuffix()
	candidates := []string{
		filepath.Join(m.exeDir, "bin", fileName),
		filepath.Join(m.exeDir, fileName),
		filepath.Join(m.binDir, fileName),
	}
	for _, c := range candidates {
		if info, err := os.Stat(c); err == nil && !info.IsDir() && info.Size() > 0 {
			return c
		}
	}
	if found, err := exec.LookPath(baseName); err == nil {
		return found
	}
	return ""
}

func (m *EngineManager) probeYtDlpVersion(ytDlpPath string) string {
	if ytDlpPath == "" {
		return "unknown"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, ytDlpPath, "--version")
	cmd.Env = m.BuildCmdEnv()
	out, err := cmd.Output()
	if err != nil {
		return "unknown"
	}
	ver := strings.TrimSpace(string(out))
	if ver == "" {
		return "unknown"
	}
	return ver
}

func (m *EngineManager) discoverTools() {
	yt := m.findTool("yt-dlp")
	ff := m.findTool("ffmpeg")
	fp := m.findTool("ffprobe")
	qjs := m.findTool("qjs")

	ver := ""
	if yt != "" {
		ver = m.probeYtDlpVersion(yt)
	}

	m.mu.Lock()
	m.ytDlpPath = yt
	m.ffmpegPath = ff
	m.ffprobePath = fp
	m.qjsPath = qjs
	if ver != "" {
		m.ytDlpVersion = ver
	}
	m.mu.Unlock()
}

func (m *EngineManager) Snapshot() EngineSnapshot {
	m.mu.RLock()
	defer m.mu.RUnlock()
	jsRT := ""
	if m.qjsPath != "" {
		jsRT = "quickjs"
	}
	ver := m.ytDlpVersion
	if ver == "" {
		ver = "unknown"
	}
	return EngineSnapshot{
		State:           m.state,
		Message:         m.message,
		Percent:         m.percent,
		YtDlpPath:       m.ytDlpPath,
		YtDlpVersion:    ver,
		FFmpegPath:      m.ffmpegPath,
		FFmpegAvailable: m.ffmpegPath != "",
		FFprobePath:     m.ffprobePath,
		QjsPath:         m.qjsPath,
		JSRuntime:       jsRT,
		BinDir:          m.binDir,
		DownloadsDir:    m.downloadsDir,
		WorkDir:         m.workDir,
	}
}

func (m *EngineManager) setStatus(state, message string, percent float64) {
	m.mu.Lock()
	m.state = state
	m.message = message
	m.percent = percent
	m.mu.Unlock()
}

func (m *EngineManager) StartBootstrap() {
	m.discoverTools()
	snap := m.Snapshot()

	if runtime.GOOS != "windows" || m.noBootstrap {
		if snap.YtDlpPath != "" {
			m.setStatus("ready", "元件就緒", 100)
		} else {
			m.setStatus("error", "找不到 yt-dlp 執行檔，請確認已安裝 yt-dlp 並加入 PATH。", 0)
		}
		return
	}

	m.mu.RLock()
	needQjs := m.qjsPath == "" && !m.qjsAttempted
	needAny := m.ytDlpPath == "" || m.ffmpegPath == "" || m.ffprobePath == "" || needQjs
	alreadyRunning := m.state == "downloading" && m.updating
	m.mu.RUnlock()

	if !needAny {
		m.setStatus("ready", "元件就緒", 100)
		return
	}
	if alreadyRunning {
		return
	}

	m.mu.Lock()
	m.updating = true
	m.state = "downloading"
	m.message = "首次啟動正在準備下載必要元件..."
	m.percent = 2
	m.mu.Unlock()

	go m.runWindowsBootstrap()
}

func (m *EngineManager) RetryBootstrap() {
	m.mu.Lock()
	if m.updating {
		m.mu.Unlock()
		return
	}
	m.qjsAttempted = false
	m.mu.Unlock()
	m.StartBootstrap()
}

type bootstrapItem struct {
	name     string
	label    string
	url      string
	gzip     bool
	optional bool
}

func (m *EngineManager) runWindowsBootstrap() {
	defer func() {
		m.mu.Lock()
		m.updating = false
		m.mu.Unlock()
	}()

	if err := os.MkdirAll(m.binDir, 0o755); err != nil {
		m.setStatus("error", fmt.Sprintf("無法建立元件目錄：%v", err), 0)
		return
	}

	snap := m.Snapshot()
	var items []bootstrapItem
	if snap.YtDlpPath == "" {
		items = append(items, bootstrapItem{name: "yt-dlp.exe", label: "yt-dlp 解析引擎", url: ytDlpDownloadURL})
	}
	if snap.QjsPath == "" && !m.qjsAttempted {
		m.mu.Lock()
		m.qjsAttempted = true
		m.mu.Unlock()
		items = append(items, bootstrapItem{name: "qjs.exe", label: "QuickJS 執行環境", url: qjsDownloadURL, optional: true})
	}
	if snap.FFmpegPath == "" {
		items = append(items, bootstrapItem{name: "ffmpeg.exe", label: "FFmpeg 轉檔引擎", url: ffmpegDownloadURL, gzip: true})
	}
	if snap.FFprobePath == "" {
		items = append(items, bootstrapItem{name: "ffprobe.exe", label: "FFprobe 偵測工具", url: ffprobeDownloadURL, gzip: true})
	}

	total := len(items)
	for i, item := range items {
		basePct := float64(i) / float64(maxInt(total, 1)) * 100.0
		spanPct := 100.0 / float64(maxInt(total, 1))
		destPath := filepath.Join(m.binDir, item.name)

		fmt.Printf("[MediaDrop] 正在下載 %s (%s)...\n", item.label, item.name)
		m.setStatus("downloading", fmt.Sprintf("正在下載 %s (%d/%d)...", item.label, i+1, total), basePct+1)

		err := downloadBinaryAtomically(item.url, destPath, item.gzip, func(pct float64) {
			overall := basePct + (pct/100.0)*spanPct
			msg := fmt.Sprintf("正在下載 %s (%d/%d)... %.0f%%", item.label, i+1, total, pct)
			m.setStatus("downloading", msg, overall)
		})
		if err != nil {
			if item.optional {
				fmt.Printf("[MediaDrop] 警告：%s 下載失敗（已略過）：%v\n", item.label, err)
				continue
			}
			errMsg := fmt.Sprintf("下載 %s 失敗：%v（請檢查網路或防火牆設定後點「重試下載」）", item.label, err)
			fmt.Printf("[MediaDrop] 錯誤：%s\n", errMsg)
			m.setStatus("error", errMsg, basePct)
			return
		}
	}

	m.discoverTools()
	finalSnap := m.Snapshot()
	if finalSnap.YtDlpPath == "" || finalSnap.FFmpegPath == "" {
		m.setStatus("error", "元件安裝不完整，請點擊「重試下載」。", 0)
		return
	}
	fmt.Printf("[MediaDrop] 所有必要元件已就緒 (yt-dlp %s)\n", finalSnap.YtDlpVersion)
	m.setStatus("ready", "元件就緒", 100)
}

func (m *EngineManager) UpdateYtDlp(ctx context.Context) (string, error) {
	if runtime.GOOS != "windows" {
		m.discoverTools()
		snap := m.Snapshot()
		if snap.YtDlpPath == "" {
			return "", fmt.Errorf("找不到 yt-dlp 執行檔")
		}
		return snap.YtDlpVersion, nil
	}

	if err := os.MkdirAll(m.binDir, 0o755); err != nil {
		return "", fmt.Errorf("無法建立元件目錄: %w", err)
	}
	destPath := filepath.Join(m.binDir, "yt-dlp.exe")
	if err := downloadBinaryAtomicallyWithContext(ctx, ytDlpDownloadURL, destPath, false, nil); err != nil {
		return "", fmt.Errorf("下載新版 yt-dlp 失敗: %w", err)
	}
	m.discoverTools()
	return m.Snapshot().YtDlpVersion, nil
}

func downloadBinaryAtomically(url, destPath string, isGzip bool, onProgress func(float64)) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	return downloadBinaryAtomicallyWithContext(ctx, url, destPath, isGzip, onProgress)
}

func downloadBinaryAtomicallyWithContext(ctx context.Context, url, destPath string, isGzip bool, onProgress func(float64)) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "MediaDrop-Desktop/1.1")

	client := &http.Client{Timeout: 5 * time.Minute}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}

	tmpPath := destPath + ".tmp"
	_ = os.Remove(tmpPath)

	outFile, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}

	cleanupOnErr := func(e error) error {
		_ = outFile.Close()
		_ = os.Remove(tmpPath)
		return e
	}

	contentLen := resp.ContentLength
	var readBytes int64
	progressReader := &countingReader{
		r: resp.Body,
		onRead: func(n int) {
			readBytes += int64(n)
			if onProgress != nil && contentLen > 0 {
				pct := float64(readBytes) / float64(contentLen) * 100.0
				if pct > 99.5 {
					pct = 99.5
				}
				onProgress(pct)
			}
		},
	}

	var src io.Reader = progressReader
	var gz *gzip.Reader
	if isGzip {
		gz, err = gzip.NewReader(progressReader)
		if err != nil {
			return cleanupOnErr(fmt.Errorf("解壓縮失敗: %w", err))
		}
		src = gz
	}

	if _, err := io.Copy(outFile, src); err != nil {
		if gz != nil {
			_ = gz.Close()
		}
		return cleanupOnErr(err)
	}
	if gz != nil {
		if err := gz.Close(); err != nil {
			return cleanupOnErr(err)
		}
	}

	// Must close file handle before renaming on Windows.
	if err := outFile.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}

	_ = os.Remove(destPath)
	if err := os.Rename(tmpPath, destPath); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}

	if onProgress != nil {
		onProgress(100)
	}
	return nil
}

type countingReader struct {
	r      io.Reader
	onRead func(int)
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	if n > 0 && c.onRead != nil {
		c.onRead(n)
	}
	return n, err
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
