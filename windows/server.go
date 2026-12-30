package main

import (
	"context"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

//go:embed static/*
var embeddedStatic embed.FS

const (
	taskTTL        = 2 * time.Hour
	maxJSONBody    = 64 * 1024
	maxWorkerSlots = 2
)

type TaskRecord struct {
	ID              string   `json:"id"`
	URL             string   `json:"url"`
	Format          string   `json:"format"`
	Quality         string   `json:"quality"`
	Title           string   `json:"title"`
	Platform        string   `json:"platform"`
	Thumbnail       *string  `json:"thumbnail"`
	Status          string   `json:"status"`
	Stage           string   `json:"stage"`
	Percent         float64  `json:"percent"`
	DownloadedBytes int64    `json:"downloaded_bytes"`
	TotalBytes      int64    `json:"total_bytes"`
	Speed           float64  `json:"speed"`
	ETA             *int64   `json:"eta"`
	FileSize        int64    `json:"file_size"`
	DownloadName    *string  `json:"download_name"`
	SavedCopyPath   *string  `json:"saved_copy_path"`
	Error           *string  `json:"error"`
	CreatedAt       float64  `json:"created_at"`
	CompletedAt     *float64 `json:"completed_at"`

	filePath string
}

func (t *TaskRecord) clonePublic() TaskRecord {
	cp := *t
	cp.filePath = ""
	if t.Thumbnail != nil {
		v := *t.Thumbnail
		cp.Thumbnail = &v
	}
	if t.ETA != nil {
		v := *t.ETA
		cp.ETA = &v
	}
	if t.DownloadName != nil {
		v := *t.DownloadName
		cp.DownloadName = &v
	}
	if t.SavedCopyPath != nil {
		v := *t.SavedCopyPath
		cp.SavedCopyPath = &v
	}
	if t.Error != nil {
		v := *t.Error
		cp.Error = &v
	}
	if t.CompletedAt != nil {
		v := *t.CompletedAt
		cp.CompletedAt = &v
	}
	return cp
}

type Server struct {
	eng      *EngineManager
	staticFS fs.FS
	sem      chan struct{}

	mu    sync.Mutex
	tasks map[string]*TaskRecord
}

func NewServer(eng *EngineManager) *Server {
	sub, err := fs.Sub(embeddedStatic, "static")
	if err != nil {
		panic(fmt.Sprintf("embedded static dir error: %v", err))
	}
	return &Server{
		eng:      eng,
		staticFS: sub,
		sem:      make(chan struct{}, maxWorkerSlots),
		tasks:    make(map[string]*TaskRecord),
	}
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	reqPath := r.URL.Path

	switch {
	case r.Method == http.MethodGet && (reqPath == "/" || reqPath == "/index.html"):
		s.serveEmbeddedFile(w, "index.html", "text/html; charset=utf-8", nil)
	case r.Method == http.MethodGet && reqPath == "/manifest.webmanifest":
		s.serveEmbeddedFile(w, "manifest.webmanifest", "application/manifest+json; charset=utf-8", nil)
	case r.Method == http.MethodGet && reqPath == "/sw.js":
		s.serveEmbeddedFile(w, "sw.js", "application/javascript; charset=utf-8", map[string]string{
			"Service-Worker-Allowed": "/",
		})
	case r.Method == http.MethodGet && reqPath == "/icon.svg":
		s.serveEmbeddedFile(w, "icon.svg", "image/svg+xml", nil)
	case r.Method == http.MethodGet && strings.HasPrefix(reqPath, "/static/"):
		rel := strings.TrimPrefix(path.Clean(reqPath), "/static/")
		if rel == "" || strings.Contains(rel, "..") {
			writeJSON(w, http.StatusNotFound, map[string]string{"detail": "找不到靜態資源。"})
			return
		}
		s.serveEmbeddedFile(w, rel, "", nil)
	case r.Method == http.MethodGet && reqPath == "/api/health":
		s.handleHealth(w)
	case r.Method == http.MethodPost && reqPath == "/api/engine/update":
		s.handleEngineUpdate(w, r)
	case r.Method == http.MethodPost && reqPath == "/api/engine/retry":
		s.handleEngineRetry(w)
	case r.Method == http.MethodPost && reqPath == "/api/open-downloads":
		s.handleOpenDownloads(w)
	case r.Method == http.MethodPost && reqPath == "/api/inspect":
		s.handleInspect(w, r)
	case r.Method == http.MethodGet && reqPath == "/api/downloads":
		s.handleListDownloads(w)
	case r.Method == http.MethodPost && reqPath == "/api/downloads":
		s.handleCreateDownload(w, r)
	case strings.HasPrefix(reqPath, "/api/downloads/"):
		s.handleDownloadItem(w, r, strings.TrimPrefix(reqPath, "/api/downloads/"))
	default:
		writeJSON(w, http.StatusNotFound, map[string]string{"detail": "找不到此路徑。"})
	}
}

func (s *Server) serveEmbeddedFile(w http.ResponseWriter, name, contentType string, extraHeaders map[string]string) {
	data, err := fs.ReadFile(s.staticFS, name)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"detail": "找不到檔案。"})
		return
	}
	if contentType == "" {
		ext := strings.ToLower(path.Ext(name))
		switch ext {
		case ".css":
			contentType = "text/css; charset=utf-8"
		case ".js":
			contentType = "application/javascript; charset=utf-8"
		case ".svg":
			contentType = "image/svg+xml"
		case ".json", ".webmanifest":
			contentType = "application/json; charset=utf-8"
		default:
			contentType = mime.TypeByExtension(ext)
			if contentType == "" {
				contentType = "application/octet-stream"
			}
		}
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Length", fmt.Sprintf("%d", len(data)))
	for k, v := range extraHeaders {
		w.Header().Set(k, v)
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (s *Server) handleHealth(w http.ResponseWriter) {
	snap := s.eng.Snapshot()
	payload := map[string]any{
		"status":            "ok",
		"yt_dlp_version":    snap.YtDlpVersion,
		"ffmpeg_available":  snap.FFmpegAvailable,
		"ffmpeg_path":       nullableString(snap.FFmpegPath),
		"js_runtime":        nullableString(snap.JSRuntime),
		"auto_save_dir":     snap.DownloadsDir,
		"server_mode":       "desktop",
		"can_update_engine": true,
		"can_open_folder":   true,
		"engine_state":      snap.State,
		"engine_message":    snap.Message,
		"engine_percent":    snap.Percent,
	}
	writeJSON(w, http.StatusOK, payload)
}

func (s *Server) handleEngineUpdate(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
	defer cancel()
	ver, err := s.eng.UpdateYtDlp(ctx)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"detail": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"status":         "ok",
		"yt_dlp_version": ver,
		"message":        fmt.Sprintf("yt-dlp %s 已就緒", ver),
	})
}

func (s *Server) handleEngineRetry(w http.ResponseWriter) {
	s.eng.RetryBootstrap()
	writeJSON(w, http.StatusOK, map[string]string{"status": "retrying"})
}

func (s *Server) handleOpenDownloads(w http.ResponseWriter) {
	dir := s.eng.Snapshot().DownloadsDir
	if err := os.MkdirAll(dir, 0o755); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"detail": "無法建立下載資料夾。"})
		return
	}
	if err := openFolder(dir); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"detail": "無法自動開啟資料夾，請手動前往：" + dir})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "opened", "path": dir})
}

func (s *Server) handleInspect(w http.ResponseWriter, r *http.Request) {
	var body struct {
		URL string `json:"url"`
	}
	if err := readJSONBody(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"detail": err.Error()})
		return
	}
	if snap := s.eng.Snapshot(); snap.State == "downloading" {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"detail": "元件仍在下載初始化中，請稍候幾秒再試。"})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	info, err := InspectURL(ctx, s.eng, body.URL)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"detail": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, info)
}

func (s *Server) handleListDownloads(w http.ResponseWriter) {
	s.mu.Lock()
	list := make([]TaskRecord, 0, len(s.tasks))
	for _, t := range s.tasks {
		list = append(list, t.clonePublic())
	}
	s.mu.Unlock()

	sort.Slice(list, func(i, j int) bool {
		return list[i].CreatedAt > list[j].CreatedAt
	})
	if len(list) > 25 {
		list = list[:25]
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleCreateDownload(w http.ResponseWriter, r *http.Request) {
	var body struct {
		URL       string  `json:"url"`
		Format    string  `json:"format"`
		Quality   string  `json:"quality"`
		Title     *string `json:"title"`
		Platform  *string `json:"platform"`
		Thumbnail *string `json:"thumbnail"`
	}
	if err := readJSONBody(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"detail": err.Error()})
		return
	}

	cleanURL, err := ValidateURL(body.URL)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"detail": err.Error()})
		return
	}
	if snap := s.eng.Snapshot(); snap.State == "downloading" {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"detail": "元件仍在下載初始化中，請稍候幾秒再試。"})
		return
	}

	fmtType := strings.ToLower(strings.TrimSpace(body.Format))
	if fmtType == "" {
		fmtType = "mp4"
	}
	if fmtType != "mp4" && fmtType != "mp3" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"detail": "不支援的格式，請選擇 MP4 或 MP3。"})
		return
	}
	quality := strings.TrimSpace(body.Quality)
	if quality == "" {
		quality = "best"
	}

	s.cleanupExpiredTasks()

	taskID := newTaskID()
	title := "正在取得影片標題..."
	if body.Title != nil && strings.TrimSpace(*body.Title) != "" {
		title = strings.TrimSpace(*body.Title)
	}
	platform := "Web Media"
	if body.Platform != nil && strings.TrimSpace(*body.Platform) != "" {
		platform = strings.TrimSpace(*body.Platform)
	}

	task := &TaskRecord{
		ID:        taskID,
		URL:       cleanURL,
		Format:    fmtType,
		Quality:   quality,
		Title:     title,
		Platform:  platform,
		Thumbnail: body.Thumbnail,
		Status:    "queued",
		Stage:     "排隊中...",
		Percent:   0,
		CreatedAt: float64(time.Now().UnixNano()) / 1e9,
	}

	s.mu.Lock()
	s.tasks[taskID] = task
	pub := task.clonePublic()
	s.mu.Unlock()

	go s.runDownloadJob(taskID, cleanURL, fmtType, quality)
	writeJSON(w, http.StatusCreated, pub)
}

func (s *Server) runDownloadJob(taskID, rawURL, fmtType, quality string) {
	s.sem <- struct{}{}
	defer func() { <-s.sem }()

	s.mu.Lock()
	task := s.tasks[taskID]
	if task == nil {
		s.mu.Unlock()
		return
	}
	task.Status = "downloading"
	task.Stage = "準備下載中..."
	s.mu.Unlock()

	result, err := DownloadMedia(context.Background(), s.eng, DownloadJobRequest{
		TaskID:  taskID,
		URL:     rawURL,
		Format:  fmtType,
		Quality: quality,
	}, func(upd ProgressUpdate) {
		s.mu.Lock()
		t := s.tasks[taskID]
		if t != nil {
			t.Status = upd.Status
			t.Stage = upd.Stage
			t.Percent = upd.Percent
			if upd.Status == "downloading" {
				t.DownloadedBytes = upd.DownloadedBytes
				t.TotalBytes = upd.TotalBytes
				t.Speed = upd.Speed
				t.ETA = upd.ETA
			}
		}
		s.mu.Unlock()
	})

	now := float64(time.Now().UnixNano()) / 1e9
	s.mu.Lock()
	defer s.mu.Unlock()
	t := s.tasks[taskID]
	if t == nil {
		if result != nil && result.FilePath != "" {
			_ = os.Remove(result.FilePath)
		}
		return
	}

	if err != nil {
		msg := err.Error()
		t.Status = "failed"
		t.Stage = "下載失敗"
		t.Error = &msg
		t.CompletedAt = &now
		return
	}

	zero := int64(0)
	t.Status = "completed"
	if result.SavedCopyPath != "" {
		t.Stage = "已存至 下載/MediaDrop"
		savedCopy := result.SavedCopyPath
		t.SavedCopyPath = &savedCopy
	} else {
		t.Stage = "下載完成"
	}
	t.Percent = 100
	t.Speed = 0
	t.ETA = &zero
	t.FileSize = result.FileSize
	dlName := result.DownloadName
	t.DownloadName = &dlName
	if result.Title != "" {
		t.Title = result.Title
	}
	if result.Platform != "" {
		t.Platform = result.Platform
	}
	t.filePath = result.FilePath
	t.CompletedAt = &now
}

func (s *Server) handleDownloadItem(w http.ResponseWriter, r *http.Request, rest string) {
	parts := strings.Split(strings.Trim(rest, "/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		writeJSON(w, http.StatusNotFound, map[string]string{"detail": "找不到此下載任務。"})
		return
	}
	taskID := parts[0]

	if r.Method == http.MethodGet && len(parts) == 1 {
		s.mu.Lock()
		task := s.tasks[taskID]
		var pub *TaskRecord
		if task != nil {
			cp := task.clonePublic()
			pub = &cp
		}
		s.mu.Unlock()
		if pub == nil {
			writeJSON(w, http.StatusNotFound, map[string]string{"detail": "找不到此下載任務。"})
			return
		}
		writeJSON(w, http.StatusOK, pub)
		return
	}

	if r.Method == http.MethodGet && len(parts) == 2 && parts[1] == "file" {
		s.mu.Lock()
		task := s.tasks[taskID]
		if task == nil {
			s.mu.Unlock()
			writeJSON(w, http.StatusNotFound, map[string]string{"detail": "找不到此下載任務。"})
			return
		}
		if task.Status != "completed" || task.filePath == "" {
			s.mu.Unlock()
			writeJSON(w, http.StatusConflict, map[string]string{"detail": "檔案尚未準備完成。"})
			return
		}
		fp := task.filePath
		dlName := "media." + task.Format
		if task.DownloadName != nil && *task.DownloadName != "" {
			dlName = *task.DownloadName
		}
		fmtType := task.Format
		s.mu.Unlock()

		f, err := os.Open(fp)
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]string{"detail": "檔案已過期或被移除。"})
			return
		}
		defer f.Close()
		stat, err := f.Stat()
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]string{"detail": "無法讀取檔案。"})
			return
		}

		mediaType := "video/mp4"
		if fmtType == "mp3" {
			mediaType = "audio/mpeg"
		}
		asciiFallback := fmt.Sprintf("media_%s.%s", taskID, fmtType)
		encoded := url.PathEscape(dlName)
		w.Header().Set("Content-Type", mediaType)
		w.Header().Set("Content-Length", fmt.Sprintf("%d", stat.Size()))
		w.Header().Set("Content-Disposition", fmt.Sprintf(
			`attachment; filename="%s"; filename*=UTF-8''%s`,
			asciiFallback, encoded,
		))
		w.WriteHeader(http.StatusOK)
		_, _ = io.Copy(w, f)
		return
	}

	if r.Method == http.MethodDelete && len(parts) == 1 {
		s.mu.Lock()
		task := s.tasks[taskID]
		if task == nil {
			s.mu.Unlock()
			writeJSON(w, http.StatusNotFound, map[string]string{"detail": "找不到此下載任務。"})
			return
		}
		fp := task.filePath
		delete(s.tasks, taskID)
		s.mu.Unlock()

		// Only remove temporary work file, never the user's saved copy in Downloads/MediaDrop.
		if fp != "" {
			_ = os.Remove(fp)
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
		return
	}

	writeJSON(w, http.StatusNotFound, map[string]string{"detail": "找不到此路徑。"})
}

func (s *Server) cleanupExpiredTasks() {
	now := float64(time.Now().UnixNano()) / 1e9
	cutoff := taskTTL.Seconds()
	var toDelete []string

	s.mu.Lock()
	for id, t := range s.tasks {
		if t.Status != "completed" && t.Status != "failed" {
			continue
		}
		ref := t.CreatedAt
		if t.CompletedAt != nil {
			ref = *t.CompletedAt
		}
		if now-ref > cutoff {
			if t.filePath != "" {
				toDelete = append(toDelete, t.filePath)
			}
			delete(s.tasks, id)
		}
	}
	s.mu.Unlock()

	for _, fp := range toDelete {
		_ = os.Remove(fp)
	}
}

func (s *Server) CleanupWorkDir() {
	workDir := s.eng.Snapshot().WorkDir
	if workDir == "" {
		return
	}
	entries, err := os.ReadDir(workDir)
	if err != nil {
		return
	}
	for _, e := range entries {
		_ = os.RemoveAll(filepath.Join(workDir, e.Name()))
	}
}

func readJSONBody(r *http.Request, dst any) error {
	defer r.Body.Close()
	limited := io.LimitReader(r.Body, maxJSONBody+1)
	raw, err := io.ReadAll(limited)
	if err != nil {
		return fmt.Errorf("讀取請求內容失敗。")
	}
	if len(raw) == 0 || len(raw) > maxJSONBody {
		return fmt.Errorf("無效的請求內容。")
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		return fmt.Errorf("請求格式必須為有效的 JSON。")
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	raw, err := json.Marshal(payload)
	if err != nil {
		http.Error(w, `{"detail":"JSON encode error"}`, http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Length", fmt.Sprintf("%d", len(raw)))
	w.WriteHeader(status)
	_, _ = w.Write(raw)
}

func nullableString(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func newTaskID() string {
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%x", time.Now().UnixNano())[:12]
	}
	return hex.EncodeToString(b)
}
