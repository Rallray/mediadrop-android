package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type QualityOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
	Badge string `json:"badge"`
}

var audioQualities = []QualityOption{
	{Value: "320", Label: "320 kbps", Badge: "極高音質"},
	{Value: "256", Label: "256 kbps", Badge: "高音質"},
	{Value: "192", Label: "192 kbps", Badge: "標準推薦"},
	{Value: "128", Label: "128 kbps", Badge: "輕量省空間"},
}

var platformLabels = []struct {
	prefix string
	label  string
}{
	{"youtube", "YouTube"},
	{"bilibilibangumi", "Bilibili"},
	{"bilibili", "Bilibili"},
	{"vimeo", "Vimeo"},
	{"twitch", "Twitch"},
	{"soundcloud", "SoundCloud"},
	{"tiktok", "TikTok"},
	{"twitter", "X / Twitter"},
	{"instagram", "Instagram"},
	{"facebook", "Facebook"},
	{"dailymotion", "Dailymotion"},
	{"niconico", "Niconico"},
}

var standardHeights = map[int]bool{
	2160: true, 1440: true, 1080: true, 720: true, 480: true, 360: true,
}

var (
	reExtractURL      = regexp.MustCompile(`https?://\S+`)
	reIllegalFileChar = regexp.MustCompile(`[\\/:*?"<>|\r\n\t]+`)
	reMultiSpace      = regexp.MustCompile(`\s+`)
	reANSI            = regexp.MustCompile(`\x1b\[[0-9;]*m`)
	reDigitsOnly      = regexp.MustCompile(`^\d+$`)
)

type MediaInfo struct {
	URL            string          `json:"url"`
	WebpageURL     string          `json:"webpage_url"`
	Title          string          `json:"title"`
	Uploader       string          `json:"uploader"`
	Duration       *float64        `json:"duration"`
	DurationString string          `json:"duration_string"`
	Thumbnail      *string         `json:"thumbnail"`
	Platform       string          `json:"platform"`
	IsAudioOnly    bool            `json:"is_audio_only"`
	Resolutions    []QualityOption `json:"resolutions"`
	AudioQualities []QualityOption `json:"audio_qualities"`
}

type DownloadJobRequest struct {
	TaskID  string
	URL     string
	Format  string
	Quality string
}

type ProgressUpdate struct {
	Status          string
	Stage           string
	Percent         float64
	DownloadedBytes int64
	TotalBytes      int64
	Speed           float64
	ETA             *int64
}

type DownloadResult struct {
	FilePath      string
	SavedCopyPath string
	DownloadName  string
	Title         string
	FileSize      int64
	Ext           string
	Platform      string
}

type ytFormat struct {
	VCodec string `json:"vcodec"`
	Height *int   `json:"height"`
}

type ytThumbnail struct {
	URL string `json:"url"`
}

type ytInfoJSON struct {
	Type         string        `json:"_type"`
	Entries      []ytInfoJSON  `json:"entries"`
	WebpageURL   string        `json:"webpage_url"`
	Title        string        `json:"title"`
	Uploader     string        `json:"uploader"`
	Channel      string        `json:"channel"`
	Duration     *float64      `json:"duration"`
	Thumbnail    string        `json:"thumbnail"`
	Thumbnails   []ytThumbnail `json:"thumbnails"`
	ExtractorKey string        `json:"extractor_key"`
	Extractor    string        `json:"extractor"`
	Formats      []ytFormat    `json:"formats"`
}

func isBlockedIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	return ip.IsPrivate() ||
		ip.IsLoopback() ||
		ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() ||
		ip.IsMulticast() ||
		ip.IsUnspecified()
}

func isPrivateOrLocalHost(hostname string) bool {
	lowered := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(hostname)), ".")
	if lowered == "localhost" || lowered == "localhost.localdomain" || strings.HasSuffix(lowered, ".local") {
		return true
	}
	if ip := net.ParseIP(lowered); ip != nil {
		return isBlockedIP(ip)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, lowered)
	if err != nil {
		// Let yt-dlp handle DNS resolution if offline/transient.
		return false
	}
	for _, entry := range ips {
		if isBlockedIP(entry.IP) {
			return true
		}
	}
	return false
}

func ValidateURL(rawURL string) (string, error) {
	u := strings.TrimSpace(rawURL)
	if u == "" {
		return "", errors.New("請先貼上影片或音訊連結。")
	}

	if !strings.HasPrefix(strings.ToLower(u), "http://") && !strings.HasPrefix(strings.ToLower(u), "https://") {
		if match := reExtractURL.FindString(u); match != "" {
			u = strings.TrimRight(match, ".,);!?。，！？】」》）")
		}
	}

	parsed, err := url.Parse(u)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return "", errors.New("連結格式無效，請輸入以 http:// 或 https:// 開頭的完整網址。")
	}

	hostname := parsed.Hostname()
	if hostname == "" || isPrivateOrLocalHost(hostname) {
		return "", errors.New("不支援本機或內網位址，請輸入公開的影片網址。")
	}
	return u, nil
}

func SanitizeFilename(name, ext string) string {
	base := name
	if strings.TrimSpace(base) == "" {
		base = "media"
	}
	cleaned := reIllegalFileChar.ReplaceAllString(base, " ")
	cleaned = reMultiSpace.ReplaceAllString(cleaned, " ")
	cleaned = strings.Trim(cleaned, ". ")
	if cleaned == "" {
		cleaned = "media"
	}
	runes := []rune(cleaned)
	if len(runes) > 120 {
		cleaned = strings.TrimRight(string(runes[:120]), ". ")
		if cleaned == "" {
			cleaned = "media"
		}
	}
	cleanExt := strings.TrimLeft(strings.TrimSpace(ext), ".")
	if cleanExt == "" {
		cleanExt = "mp4"
	}
	return cleaned + "." + cleanExt
}

func FormatDuration(seconds *float64) string {
	if seconds == nil || math.IsNaN(*seconds) || math.IsInf(*seconds, 0) {
		return "--:--"
	}
	total := int64(*seconds)
	if total < 0 {
		total = 0
	}
	hours := total / 3600
	rem := total % 3600
	minutes := rem / 60
	secs := rem % 60
	if hours > 0 {
		return fmt.Sprintf("%d:%02d:%02d", hours, minutes, secs)
	}
	return fmt.Sprintf("%d:%02d", minutes, secs)
}

func FormatPlatform(extractorKey string) string {
	if strings.TrimSpace(extractorKey) == "" {
		return "Web Media"
	}
	key := strings.ToLower(extractorKey)
	for _, p := range platformLabels {
		if strings.HasPrefix(key, p.prefix) {
			return p.label
		}
	}
	return extractorKey
}

func TranslateYtDlpError(raw string) string {
	lower := strings.ToLower(raw)
	switch {
	case strings.Contains(lower, "drm"):
		return "此影片受 DRM 加密保護，基於版權與技術限制無法下載。"
	case strings.Contains(lower, "private video") || strings.Contains(lower, "sign in") || strings.Contains(lower, "login"):
		return "此影片為私人內容或需要登入帳號才能存取，無法直接下載。"
	case strings.Contains(lower, "video unavailable") || strings.Contains(lower, "not available"):
		return "影片目前無法存取，可能已被刪除或有地區播放限制。"
	case strings.Contains(lower, "unsupported url"):
		return "目前無法識別此網址，請確認連結是否為支援的公開影片頁面。"
	case strings.Contains(lower, "timed out") || strings.Contains(lower, "urlopen error") || strings.Contains(lower, "connection"):
		return "連線至來源網站逾時或失敗，請檢查網路狀態後再試一次。"
	}
	clean := strings.TrimSpace(reANSI.ReplaceAllString(raw, ""))
	runes := []rune(clean)
	if len(runes) > 240 {
		clean = string(runes[:240])
	}
	if clean == "" {
		return "處理連結時發生未知錯誤。"
	}
	return "處理連結時發生錯誤：" + clean
}

func ExtractResolutions(formats []ytFormat) ([]QualityOption, bool) {
	heightSet := make(map[int]bool)
	hasVideo := false

	for _, f := range formats {
		if f.VCodec != "" && f.VCodec != "none" {
			hasVideo = true
			if f.Height != nil && *f.Height >= 144 {
				heightSet[*f.Height] = true
			}
		}
	}

	if !hasVideo {
		return []QualityOption{}, true
	}

	heights := make([]int, 0, len(heightSet))
	for h := range heightSet {
		heights = append(heights, h)
	}
	sort.Sort(sort.Reverse(sort.IntSlice(heights)))

	selected := make([]int, 0, 6)
	seen := make(map[int]bool)
	for _, h := range heights {
		if standardHeights[h] || h >= 360 {
			if !seen[h] {
				selected = append(selected, h)
				seen[h] = true
			}
		}
		if len(selected) >= 6 {
			break
		}
	}

	options := make([]QualityOption, 0, 1+len(selected))
	options = append(options, QualityOption{
		Value: "best",
		Label: "最佳畫質 (自動)",
		Badge: "最高",
	})

	for _, h := range selected {
		badge := ""
		switch {
		case h >= 2160:
			badge = "4K"
		case h >= 1440:
			badge = "2K"
		case h >= 1080:
			badge = "Full HD"
		case h >= 720:
			badge = "HD"
		}
		options = append(options, QualityOption{
			Value: strconv.Itoa(h),
			Label: fmt.Sprintf("%dp", h),
			Badge: badge,
		})
	}
	return options, false
}

func InspectURL(ctx context.Context, eng *EngineManager, rawURL string) (*MediaInfo, error) {
	validURL, err := ValidateURL(rawURL)
	if err != nil {
		return nil, err
	}

	snap := eng.Snapshot()
	if snap.YtDlpPath == "" {
		return nil, errors.New("yt-dlp 尚未就緒，請稍候初始化完成。")
	}

	args := []string{
		"-J",
		"--no-playlist",
		"--no-warnings",
		"--no-color",
		"--encoding", "utf-8",
		"--socket-timeout", "20",
	}
	if snap.QjsPath != "" {
		args = append(args, "--js-runtimes", "quickjs:"+snap.QjsPath)
	}
	args = append(args, validURL)

	cmd := exec.CommandContext(ctx, snap.YtDlpPath, args...)
	cmd.Env = eng.BuildCmdEnv()
	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	out, err := cmd.Output()
	if err != nil {
		msg := stderr.String()
		if msg == "" {
			msg = err.Error()
		}
		return nil, errors.New(TranslateYtDlpError(msg))
	}

	var info ytInfoJSON
	if err := json.Unmarshal(out, &info); err != nil {
		return nil, errors.New("無法解析影片中繼資料，請稍後再試。")
	}

	if info.Type == "playlist" && len(info.Entries) > 0 {
		info = info.Entries[0]
	}

	resolutions, isAudioOnly := ExtractResolutions(info.Formats)

	webpageURL := info.WebpageURL
	if webpageURL == "" {
		webpageURL = validURL
	}
	title := info.Title
	if title == "" {
		title = "未命名影片"
	}
	uploader := info.Uploader
	if uploader == "" {
		uploader = info.Channel
	}
	if uploader == "" {
		uploader = "未知來源"
	}

	var thumbPtr *string
	thumb := info.Thumbnail
	if thumb == "" && len(info.Thumbnails) > 0 {
		thumb = info.Thumbnails[len(info.Thumbnails)-1].URL
	}
	if thumb != "" {
		thumbCopy := thumb
		thumbPtr = &thumbCopy
	}

	extractor := info.ExtractorKey
	if extractor == "" {
		extractor = info.Extractor
	}

	return &MediaInfo{
		URL:            validURL,
		WebpageURL:     webpageURL,
		Title:          title,
		Uploader:       uploader,
		Duration:       info.Duration,
		DurationString: FormatDuration(info.Duration),
		Thumbnail:      thumbPtr,
		Platform:       FormatPlatform(extractor),
		IsAudioOnly:    isAudioOnly,
		Resolutions:    resolutions,
		AudioQualities: audioQualities,
	}, nil
}

func parseOptInt64(s string) (int64, bool) {
	s = strings.TrimSpace(s)
	if s == "" || s == "NA" || s == "None" {
		return 0, false
	}
	if v, err := strconv.ParseInt(s, 10, 64); err == nil {
		return v, true
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
		return int64(f), true
	}
	return 0, false
}

func parseOptFloat64(s string) float64 {
	s = strings.TrimSpace(s)
	if s == "" || s == "NA" || s == "None" {
		return 0
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0
	}
	return f
}

func parseProgressLine(line, mediaType string) (ProgressUpdate, bool) {
	if !strings.HasPrefix(line, "MEDIADROP_PROG|") {
		return ProgressUpdate{}, false
	}
	parts := strings.Split(strings.TrimPrefix(line, "MEDIADROP_PROG|"), "|")
	if len(parts) < 6 {
		return ProgressUpdate{}, false
	}
	status := strings.TrimSpace(parts[0])
	switch status {
	case "downloading":
		downloaded, _ := parseOptInt64(parts[1])
		total, okTotal := parseOptInt64(parts[2])
		if !okTotal || total <= 0 {
			total, _ = parseOptInt64(parts[3])
		}
		speed := parseOptFloat64(parts[4])
		var etaPtr *int64
		if eta, ok := parseOptInt64(parts[5]); ok && eta >= 0 {
			etaCopy := eta
			etaPtr = &etaCopy
		}
		pct := 0.0
		if total > 0 {
			pct = float64(downloaded) / float64(total) * 100.0
			if pct > 99.5 {
				pct = 99.5
			}
			pct = math.Round(pct*10) / 10
		}
		return ProgressUpdate{
			Status:          "downloading",
			Stage:           "下載串流中",
			Percent:         pct,
			DownloadedBytes: downloaded,
			TotalBytes:      total,
			Speed:           speed,
			ETA:             etaPtr,
		}, true
	case "finished":
		stage := "正在合併影音為 MP4..."
		if mediaType == "mp3" {
			stage = "正在轉檔為 MP3..."
		}
		return ProgressUpdate{
			Status:  "processing",
			Stage:   stage,
			Percent: 99.5,
		}, true
	default:
		return ProgressUpdate{}, false
	}
}

func parsePostProcessLine(line, mediaType string) (ProgressUpdate, bool) {
	if !strings.HasPrefix(line, "MEDIADROP_PP|") {
		return ProgressUpdate{}, false
	}
	parts := strings.Split(strings.TrimPrefix(line, "MEDIADROP_PP|"), "|")
	if len(parts) < 1 {
		return ProgressUpdate{}, false
	}
	status := strings.TrimSpace(parts[0])
	if status == "started" || status == "processing" {
		stage := "正在封裝為 MP4..."
		if mediaType == "mp3" {
			stage = "正在轉檔為 MP3..."
		}
		return ProgressUpdate{
			Status:  "processing",
			Stage:   stage,
			Percent: 99.5,
		}, true
	}
	return ProgressUpdate{}, false
}

func parseDoneLine(line string) (extractorKey, filePath, title string, ok bool) {
	if !strings.HasPrefix(line, "MEDIADROP_DONE|") {
		return "", "", "", false
	}
	rest := strings.TrimPrefix(line, "MEDIADROP_DONE|")
	parts := strings.SplitN(rest, "|", 3)
	if len(parts) < 3 {
		return "", "", "", false
	}
	return strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1]), strings.TrimSpace(parts[2]), true
}

func DownloadMedia(
	ctx context.Context,
	eng *EngineManager,
	req DownloadJobRequest,
	progressCb func(ProgressUpdate),
) (*DownloadResult, error) {
	validURL, err := ValidateURL(req.URL)
	if err != nil {
		return nil, err
	}

	mediaType := strings.ToLower(strings.TrimSpace(req.Format))
	if mediaType != "mp4" && mediaType != "mp3" {
		return nil, errors.New("不支援的格式，請選擇 MP4 或 MP3。")
	}

	snap := eng.Snapshot()
	if snap.YtDlpPath == "" {
		return nil, errors.New("yt-dlp 尚未就緒，請稍候初始化完成。")
	}
	if mediaType == "mp3" && !snap.FFmpegAvailable {
		return nil, errors.New("系統尚未偵測到 ffmpeg，無法轉換為 MP3。")
	}

	if err := os.MkdirAll(snap.WorkDir, 0o755); err != nil {
		return nil, fmt.Errorf("無法建立暫存目錄: %w", err)
	}

	outTmpl := filepath.Join(snap.WorkDir, req.TaskID+".%(ext)s")
	args := []string{
		"--no-playlist",
		"--no-color",
		"--newline",
		"--progress",
		"--progress-delta", "0.3",
		"--encoding", "utf-8",
		"--socket-timeout", "30",
		"--retries", "3",
		"--fragment-retries", "3",
		"--progress-template", "download:MEDIADROP_PROG|%(progress.status)s|%(progress.downloaded_bytes)s|%(progress.total_bytes)s|%(progress.total_bytes_estimate)s|%(progress.speed)s|%(progress.eta)s",
		"--progress-template", "postprocess:MEDIADROP_PP|%(progress.status)s|%(progress.postprocessor)s",
		"--no-simulate",
		"--print", "after_move:MEDIADROP_DONE|%(extractor_key)s|%(filepath)s|%(title)s",
		"-o", outTmpl,
	}

	if snap.FFmpegPath != "" {
		args = append(args, "--ffmpeg-location", filepath.Dir(snap.FFmpegPath))
	}
	if snap.QjsPath != "" {
		args = append(args, "--js-runtimes", "quickjs:"+snap.QjsPath)
	}

	quality := strings.TrimSpace(req.Quality)
	if mediaType == "mp3" {
		bitrate := "192"
		switch quality {
		case "128", "192", "256", "320":
			bitrate = quality
		}
		args = append(args,
			"-f", "bestaudio/best",
			"-x",
			"--audio-format", "mp3",
			"--audio-quality", bitrate+"K",
			"--add-metadata",
		)
	} else {
		if snap.FFmpegAvailable {
			if reDigitsOnly.MatchString(quality) {
				args = append(args, "-f", fmt.Sprintf(
					"bestvideo[height<=%s][ext=mp4]+bestaudio[ext=m4a]/bestvideo[height<=%s]+bestaudio/best[height<=%s]/best",
					quality, quality, quality,
				))
			} else {
				args = append(args, "-f", "bestvideo[ext=mp4]+bestaudio[ext=m4a]/bestvideo+bestaudio/best")
			}
			args = append(args,
				"-S", "res,ext:mp4:m4a,vcodec:h264",
				"--merge-output-format", "mp4",
				"--remux-video", "mp4",
			)
		} else {
			if reDigitsOnly.MatchString(quality) {
				args = append(args, "-f", fmt.Sprintf("best[height<=%s][ext=mp4]/best[ext=mp4]/best", quality))
			} else {
				args = append(args, "-f", "best[ext=mp4]/best")
			}
		}
	}

	args = append(args, validURL)

	cmd := exec.CommandContext(ctx, snap.YtDlpPath, args...)
	cmd.Env = eng.BuildCmdEnv()

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("無法讀取下載輸出: %w", err)
	}
	stderrPipe, err := cmd.StderrPipe()
	if err != nil {
		return nil, fmt.Errorf("無法讀取錯誤輸出: %w", err)
	}

	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("啟動 yt-dlp 失敗: %w", err)
	}

	var stderrBuf limitedBuffer
	stderrBuf.limit = 16 * 1024
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		_, _ = io.Copy(&stderrBuf, stderrPipe)
	}()

	var doneExtractor, donePath, doneTitle string
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		if upd, ok := parseProgressLine(line, mediaType); ok {
			if progressCb != nil {
				progressCb(upd)
			}
			continue
		}
		if upd, ok := parsePostProcessLine(line, mediaType); ok {
			if progressCb != nil {
				progressCb(upd)
			}
			continue
		}
		if extKey, fp, t, ok := parseDoneLine(line); ok {
			doneExtractor = extKey
			donePath = fp
			doneTitle = t
		}
	}

	wg.Wait()
	waitErr := cmd.Wait()
	if waitErr != nil {
		msg := stderrBuf.String()
		if msg == "" {
			msg = waitErr.Error()
		}
		return nil, errors.New(TranslateYtDlpError(msg))
	}

	finalPath := locateOutputFile(snap.WorkDir, req.TaskID, mediaType, donePath)
	if finalPath == "" {
		return nil, errors.New("下載完成但找不到輸出檔案，請再試一次。")
	}

	stat, err := os.Stat(finalPath)
	if err != nil {
		return nil, errors.New("無法讀取輸出檔案資訊。")
	}

	actualExt := strings.TrimPrefix(strings.ToLower(filepath.Ext(finalPath)), ".")
	if actualExt == "" {
		actualExt = mediaType
	}
	title := doneTitle
	if title == "" {
		title = "media"
	}
	downloadName := SanitizeFilename(title, actualExt)

	savedCopyPath := ""
	if snap.DownloadsDir != "" {
		if copied, err := copyFileToDownloads(finalPath, downloadName, snap.DownloadsDir); err == nil {
			savedCopyPath = copied
		}
	}

	return &DownloadResult{
		FilePath:      finalPath,
		SavedCopyPath: savedCopyPath,
		DownloadName:  downloadName,
		Title:         title,
		FileSize:      stat.Size(),
		Ext:           actualExt,
		Platform:      FormatPlatform(doneExtractor),
	}, nil
}

func locateOutputFile(workDir, taskID, preferredExt, reportedPath string) string {
	if reportedPath != "" {
		if info, err := os.Stat(reportedPath); err == nil && !info.IsDir() {
			return reportedPath
		}
	}
	preferred := filepath.Join(workDir, taskID+"."+preferredExt)
	if info, err := os.Stat(preferred); err == nil && !info.IsDir() {
		return preferred
	}
	matches, err := filepath.Glob(filepath.Join(workDir, taskID+".*"))
	if err != nil || len(matches) == 0 {
		return ""
	}
	type candidate struct {
		path    string
		modTime time.Time
	}
	var cands []candidate
	for _, m := range matches {
		lower := strings.ToLower(m)
		if strings.HasSuffix(lower, ".part") || strings.HasSuffix(lower, ".ytdl") || strings.HasSuffix(lower, ".temp") {
			continue
		}
		if info, err := os.Stat(m); err == nil && !info.IsDir() {
			cands = append(cands, candidate{path: m, modTime: info.ModTime()})
		}
	}
	if len(cands) == 0 {
		return ""
	}
	sort.Slice(cands, func(i, j int) bool {
		return cands[i].modTime.After(cands[j].modTime)
	})
	return cands[0].path
}

func copyFileToDownloads(srcPath, downloadName, downloadsDir string) (string, error) {
	if err := os.MkdirAll(downloadsDir, 0o755); err != nil {
		return "", err
	}
	destPath := filepath.Join(downloadsDir, downloadName)
	ext := filepath.Ext(downloadName)
	stem := strings.TrimSuffix(downloadName, ext)
	for counter := 1; ; counter++ {
		if _, err := os.Stat(destPath); os.IsNotExist(err) {
			break
		}
		destPath = filepath.Join(downloadsDir, fmt.Sprintf("%s (%d)%s", stem, counter, ext))
	}

	src, err := os.Open(srcPath)
	if err != nil {
		return "", err
	}
	defer src.Close()

	dst, err := os.Create(destPath)
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(dst, src); err != nil {
		_ = dst.Close()
		_ = os.Remove(destPath)
		return "", err
	}
	if err := dst.Close(); err != nil {
		_ = os.Remove(destPath)
		return "", err
	}
	return destPath, nil
}

type limitedBuffer struct {
	mu    sync.Mutex
	buf   bytes.Buffer
	limit int
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.limit <= 0 {
		return len(p), nil
	}
	n := len(p)
	if n >= b.limit {
		b.buf.Reset()
		b.buf.Write(p[n-b.limit:])
		return n, nil
	}
	if b.buf.Len()+n > b.limit {
		overflow := b.buf.Len() + n - b.limit
		b.buf.Next(overflow)
	}
	b.buf.Write(p)
	return n, nil
}

func (b *limitedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}
