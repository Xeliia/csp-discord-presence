// Package settingsui serves a local, token-authenticated dark Settings UI
// over 127.0.0.1 for viewing status and editing config.toml.
package settingsui

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/Xeliia/csp-discord-presence/internal/app"
	"github.com/Xeliia/csp-discord-presence/internal/config"
	"github.com/Xeliia/csp-discord-presence/internal/monitor"
	"github.com/Xeliia/csp-discord-presence/internal/preview"
	"github.com/Xeliia/csp-discord-presence/internal/storage"
)

//go:embed web/*
var webFS embed.FS

// Deps supplies runtime dependencies for the Settings UI server.
type Deps struct {
	ConfigPath       string
	HistoryPath      string
	Version          string
	Controls         *app.Controls
	PreviewStore     *preview.Store
	RegionStore      *preview.RegionStore
	PreviewManager   *preview.Manager
	LogoPNG          []byte
	AppLogoPNG       []byte
	CaptureWindow    func() (jpegBytes []byte, winW, winH int, err error)
	CaptureForUpload func() ([]byte, error)
	CheckSupabase    func(ctx context.Context, cfg preview.Config) (preview.BucketInfo, error)
}

// Server serves the embedded Settings UI on a random 127.0.0.1 port.
type Server struct {
	deps  Deps
	token string

	mu       sync.Mutex
	listener net.Listener
	httpSrv  *http.Server
	baseURL  string
}

// New creates a lazy Settings UI Server (the HTTP listener starts on first URL/Open call).
func New(deps Deps) *Server {
	var rnd [16]byte
	_, _ = rand.Read(rnd[:])
	return &Server{
		deps:  deps,
		token: hex.EncodeToString(rnd[:]),
	}
}

// URL starts the loopback HTTP server if needed and returns the tokenized entry URL.
func (s *Server) URL() (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.baseURL != "" {
		return s.baseURL + "/?token=" + s.token, nil
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", fmt.Errorf("listen settings UI: %w", err)
	}

	mux := http.NewServeMux()
	s.registerRoutes(mux)

	srv := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	s.listener = ln
	s.httpSrv = srv
	s.baseURL = "http://" + ln.Addr().String()

	go func() {
		_ = srv.Serve(ln)
	}()

	return s.baseURL + "/?token=" + s.token, nil
}

// Open ensures the local server is running and opens the Settings UI window.
func (s *Server) Open() error {
	url, err := s.URL()
	if err != nil {
		return err
	}
	return launchAppWindow(url)
}

// Close gracefully shuts down the Settings UI server if it was started.
func (s *Server) Close() error {
	s.mu.Lock()
	srv := s.httpSrv
	s.httpSrv = nil
	s.listener = nil
	s.baseURL = ""
	s.mu.Unlock()

	if srv == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return srv.Shutdown(ctx)
}

func (s *Server) registerRoutes(mux *http.ServeMux) {
	sub, _ := fs.Sub(webFS, "web")

	mux.HandleFunc("GET /", s.handleIndex(sub))
	mux.Handle("GET /app.css", http.FileServer(http.FS(sub)))
	mux.Handle("GET /app.js", http.FileServer(http.FS(sub)))
	mux.HandleFunc("GET /logo.png", s.handleLogo)
	mux.HandleFunc("GET /app-logo.png", s.handleAppLogo)

	mux.HandleFunc("GET /api/status", s.withAPIAuth(s.handleGetStatus))
	mux.HandleFunc("GET /api/config", s.withAPIAuth(s.handleGetConfig))
	mux.HandleFunc("POST /api/config", s.withAPIAuth(s.handlePostConfig))
	mux.HandleFunc("POST /api/actions/hide", s.withAPIAuth(s.handleToggleHide))
	mux.HandleFunc("POST /api/actions/pause", s.withAPIAuth(s.handleTogglePause))

	mux.HandleFunc("GET /api/preview/config", s.withAPIAuth(s.handleGetPreviewConfig))
	mux.HandleFunc("POST /api/preview/config", s.withAPIAuth(s.handlePostPreviewConfig))
	mux.HandleFunc("DELETE /api/preview/config", s.withAPIAuth(s.handleDeletePreviewConfig))
	mux.HandleFunc("POST /api/preview/snapshot", s.withAPIAuth(s.handlePreviewSnapshot))
	mux.HandleFunc("POST /api/preview/region", s.withAPIAuth(s.handlePostPreviewRegion))
	mux.HandleFunc("DELETE /api/preview/region", s.withAPIAuth(s.handleDeletePreviewRegion))
	mux.HandleFunc("POST /api/preview/upload", s.withAPIAuth(s.handlePostPreviewUpload))
	mux.HandleFunc("POST /api/preview/remove", s.withAPIAuth(s.handlePostPreviewRemove))
}

func (s *Server) validToken(candidate string) bool {
	return subtle.ConstantTimeCompare([]byte(candidate), []byte(s.token)) == 1
}

func (s *Server) handleIndex(sub fs.FS) http.HandlerFunc {
	rawHTML, _ := fs.ReadFile(sub, "index.html")
	return func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		qToken := r.URL.Query().Get("token")
		hdrToken := r.Header.Get("X-CSP-Token")
		var cookieToken string
		if c, err := r.Cookie("csp_ui_session"); err == nil {
			cookieToken = c.Value
		}
		if !s.validToken(qToken) && !s.validToken(hdrToken) && !s.validToken(cookieToken) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if s.validToken(qToken) {
			http.SetCookie(w, &http.Cookie{
				Name:     "csp_ui_session",
				Value:    s.token,
				Path:     "/",
				HttpOnly: true,
				SameSite: http.SameSiteStrictMode,
			})
		}

		// Inject session token in meta tag so app.js can authenticate /api/*
		// calls and strip ?token= from browser history cleanly.
		page := bytes.Replace(rawHTML, []byte("__CSP_TOKEN__"), []byte(s.token), 1)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(page)
	}
}

func (s *Server) handleLogo(w http.ResponseWriter, _ *http.Request) {
	if len(s.deps.LogoPNG) == 0 {
		http.NotFound(w, nil)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	_, _ = w.Write(s.deps.LogoPNG)
}

func (s *Server) handleAppLogo(w http.ResponseWriter, _ *http.Request) {
	data := s.deps.AppLogoPNG
	if len(data) == 0 {
		data = s.deps.LogoPNG
	}
	if len(data) == 0 {
		http.NotFound(w, nil)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	_, _ = w.Write(data)
}

func (s *Server) withAPIAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.validToken(r.Header.Get("X-CSP-Token")) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" && !s.allowedOrigin(origin) {
			http.Error(w, "cross-origin request blocked", http.StatusForbidden)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		next(w, r)
	}
}

func (s *Server) allowedOrigin(origin string) bool {
	s.mu.Lock()
	base := s.baseURL
	s.mu.Unlock()
	if base != "" {
		return origin == base
	}
	return strings.HasPrefix(origin, "http://127.0.0.1:")
}

type statusResponse struct {
	Version    string      `json:"version"`
	ConfigPath string      `json:"config_path"`
	Status     statusView  `json:"status"`
	Today      todayView   `json:"today"`
}

type statusView struct {
	Activity          string `json:"activity"`
	Connection        string `json:"connection"`
	Paused            bool   `json:"paused"`
	Hidden            bool   `json:"hidden"`
	Discord           bool   `json:"discord"`
	Tracking          bool   `json:"tracking"`
	PreviewConfigured bool   `json:"preview_configured"`
	PreviewEnabled    bool   `json:"preview_enabled"`
	RegionConfigured  bool   `json:"region_configured"`
	DrawingElapsedSec int64  `json:"drawing_elapsed_sec"`
	WorkTime          string `json:"work_time"`
}

type todayView struct {
	Available   bool  `json:"available"`
	DurationSec int64 `json:"duration_sec"`
	Projects    int   `json:"projects"`
	Sessions    int   `json:"sessions"`
}

func (s *Server) handleGetStatus(w http.ResponseWriter, _ *http.Request) {
	st := s.deps.Controls.Snapshot()
	if s.deps.PreviewStore != nil {
		st.PreviewConfigured = s.deps.PreviewStore.Configured()
	}

	view := statusView{
		Activity:          activityLabel(st),
		Connection:        connectionLabel(st),
		Paused:            st.Paused,
		Hidden:            st.Hidden,
		Discord:           st.Discord,
		Tracking:          st.Tracking,
		PreviewConfigured: st.PreviewConfigured,
		PreviewEnabled:    st.PreviewEnabled,
		RegionConfigured:  s.deps.RegionStore.Configured(),
		DrawingElapsedSec: int64(st.DrawingElapsed / time.Second),
	}
	if st.WorkTime.Known {
		view.WorkTime = st.WorkTime.String()
	}

	var today todayView
	if st.Tracking && !st.TrackingUnavailable && s.deps.HistoryPath != "" {
		if d, err := storage.Today(s.deps.HistoryPath, time.Now(), st.Progress); err == nil {
			today = todayView{
				Available:   true,
				DurationSec: int64(d.Duration / time.Second),
				Projects:    d.Projects,
				Sessions:    d.Sessions,
			}
		}
	}

	writeJSON(w, http.StatusOK, statusResponse{
		Version:    s.deps.Version,
		ConfigPath: s.deps.ConfigPath,
		Status:     view,
		Today:      today,
	})
}

type configDTO struct {
	General struct {
		StartWithWindows bool   `json:"start_with_windows"`
		Tray             bool   `json:"tray"`
		ExitOnClose      bool   `json:"exit_when_csp_closes"`
		LogLevel         string `json:"log_level"`
		TitleOCR         bool   `json:"title_ocr"`
	} `json:"general"`
	Process struct {
		ExecutableNames []string `json:"executable_names"`
	} `json:"process"`
	Discord struct {
		Enabled              bool   `json:"enabled"`
		ApplicationID        string `json:"application_id"`
		Username             string `json:"username"`
		ShowDocumentName     bool   `json:"show_document_name"`
		AllowPrivateName     bool   `json:"allow_name_with_private_history"`
		ShowCanvasDimensions bool   `json:"show_canvas_dimensions"`
		ShowDockedDimensions bool   `json:"show_docked_dimensions"`
		ShowProjectTime      bool   `json:"show_project_time"`
		LogoAssetKey         string `json:"csp_logo_asset_key"`
		WorkspaceAssetKey    string `json:"csp_workspace_asset_key"`
	} `json:"discord"`
	Activity struct {
		IdleThresholdMinutes   int `json:"idle_threshold_minutes"`
		MonitorIntervalSeconds int `json:"monitor_interval_seconds"`
		DormantIntervalSeconds int `json:"dormant_interval_seconds"`
	} `json:"activity"`
	Tracking struct {
		Enabled                   bool              `json:"enabled"`
		PrivateHistory            bool              `json:"private_history"`
		CountBackgroundTime       bool              `json:"count_background_time"`
		CountIdleTime             bool              `json:"count_idle_time"`
		TrackUnsavedDocuments     bool              `json:"track_unsaved_documents"`
		CheckpointIntervalSeconds int               `json:"checkpoint_interval_seconds"`
		DefaultNamePatterns       []string          `json:"default_name_patterns"`
		ProjectIDs                map[string]string `json:"project_ids,omitempty"`
	} `json:"tracking"`
}

func toConfigDTO(s config.Settings) configDTO {
	var d configDTO
	d.General.StartWithWindows = s.General.StartWithWindows
	d.General.Tray = s.General.Tray
	d.General.ExitOnClose = s.General.ExitOnClose
	d.General.LogLevel = s.General.LogLevel
	d.General.TitleOCR = s.General.TitleOCR

	d.Process.ExecutableNames = append([]string(nil), s.Process.Names...)

	d.Discord.Enabled = s.Discord.Enabled
	d.Discord.ApplicationID = s.Discord.AppID
	d.Discord.Username = s.Discord.Username
	d.Discord.ShowDocumentName = s.Discord.ShowName
	d.Discord.AllowPrivateName = s.Discord.AllowPrivateName
	d.Discord.ShowCanvasDimensions = s.Discord.ShowDimensions
	d.Discord.ShowDockedDimensions = s.Discord.ShowDockedDimensions
	d.Discord.ShowProjectTime = s.Discord.ShowTime
	d.Discord.LogoAssetKey = s.Discord.Logo
	d.Discord.WorkspaceAssetKey = s.Discord.Workspace

	d.Activity.IdleThresholdMinutes = s.Activity.IdleMinutes
	d.Activity.MonitorIntervalSeconds = s.Activity.PollSeconds
	d.Activity.DormantIntervalSeconds = s.Activity.DormantSeconds

	d.Tracking.Enabled = s.Tracking.Enabled
	d.Tracking.PrivateHistory = s.Tracking.Private
	d.Tracking.CountBackgroundTime = s.Tracking.Background
	d.Tracking.CountIdleTime = s.Tracking.Idle
	d.Tracking.TrackUnsavedDocuments = s.Tracking.Unsaved
	d.Tracking.CheckpointIntervalSeconds = s.Tracking.CheckpointSeconds
	d.Tracking.DefaultNamePatterns = append([]string(nil), s.Tracking.DefaultPatterns...)
	d.Tracking.ProjectIDs = s.Tracking.ProjectIDs
	return d
}

func fromConfigDTO(d configDTO) config.Settings {
	var s config.Settings
	s.General.StartWithWindows = d.General.StartWithWindows
	s.General.Tray = d.General.Tray
	s.General.ExitOnClose = d.General.ExitOnClose
	s.General.LogLevel = strings.ToLower(strings.TrimSpace(d.General.LogLevel))
	s.General.TitleOCR = d.General.TitleOCR

	for _, name := range d.Process.ExecutableNames {
		if trimmed := strings.TrimSpace(name); trimmed != "" {
			s.Process.Names = append(s.Process.Names, trimmed)
		}
	}

	s.Discord.Enabled = d.Discord.Enabled
	s.Discord.AppID = strings.TrimSpace(d.Discord.ApplicationID)
	s.Discord.Username = strings.TrimPrefix(strings.TrimSpace(d.Discord.Username), "@")
	s.Discord.ShowName = d.Discord.ShowDocumentName
	s.Discord.AllowPrivateName = d.Discord.AllowPrivateName
	s.Discord.ShowDimensions = d.Discord.ShowCanvasDimensions
	s.Discord.ShowDockedDimensions = d.Discord.ShowDockedDimensions
	s.Discord.ShowTime = d.Discord.ShowProjectTime
	s.Discord.Logo = strings.TrimSpace(d.Discord.LogoAssetKey)
	s.Discord.Workspace = strings.TrimSpace(d.Discord.WorkspaceAssetKey)

	s.Activity.IdleMinutes = d.Activity.IdleThresholdMinutes
	s.Activity.PollSeconds = d.Activity.MonitorIntervalSeconds
	s.Activity.DormantSeconds = d.Activity.DormantIntervalSeconds

	s.Tracking.Enabled = d.Tracking.Enabled
	s.Tracking.Private = d.Tracking.PrivateHistory
	s.Tracking.Background = d.Tracking.CountBackgroundTime
	s.Tracking.Idle = d.Tracking.CountIdleTime
	s.Tracking.Unsaved = d.Tracking.TrackUnsavedDocuments
	s.Tracking.CheckpointSeconds = d.Tracking.CheckpointIntervalSeconds
	for _, pat := range d.Tracking.DefaultNamePatterns {
		if trimmed := strings.TrimSpace(pat); trimmed != "" {
			s.Tracking.DefaultPatterns = append(s.Tracking.DefaultPatterns, trimmed)
		}
	}
	s.Tracking.ProjectIDs = d.Tracking.ProjectIDs
	return s
}

func (s *Server) handleGetConfig(w http.ResponseWriter, _ *http.Request) {
	if s.deps.ConfigPath == "" {
		writeJSON(w, http.StatusOK, toConfigDTO(config.Defaults()))
		return
	}
	cfg, err := config.Load(s.deps.ConfigPath, false)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, toConfigDTO(cfg))
}

func (s *Server) handlePostConfig(w http.ResponseWriter, r *http.Request) {
	if s.deps.ConfigPath == "" {
		writeError(w, http.StatusBadRequest, "no config file path is configured")
		return
	}
	var dto configDTO
	dec := json.NewDecoder(io.LimitReader(r.Body, 128*1024))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&dto); err != nil {
		writeError(w, http.StatusBadRequest, "invalid settings payload: "+err.Error())
		return
	}

	next := fromConfigDTO(dto)
	// Preserve existing project_ids mappings if the caller omitted them.
	if next.Tracking.ProjectIDs == nil {
		if existing, err := config.Load(s.deps.ConfigPath, false); err == nil && len(existing.Tracking.ProjectIDs) > 0 {
			next.Tracking.ProjectIDs = existing.Tracking.ProjectIDs
		}
	}

	if err := config.Save(s.deps.ConfigPath, next); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"saved":            true,
		"restart_required": true,
		"config_path":      s.deps.ConfigPath,
	})
}

func (s *Server) handleToggleHide(w http.ResponseWriter, r *http.Request) {
	if s.deps.Controls != nil {
		s.deps.Controls.TogglePrivacy()
	}
	s.handleGetStatus(w, r)
}

func (s *Server) handleTogglePause(w http.ResponseWriter, r *http.Request) {
	if s.deps.Controls != nil {
		s.deps.Controls.TogglePause()
	}
	s.handleGetStatus(w, r)
}

type previewRegionView struct {
	Configured bool `json:"configured"`
	X          int  `json:"x"`
	Y          int  `json:"y"`
	Width      int  `json:"width"`
	Height     int  `json:"height"`
	WinWidth   int  `json:"win_width"`
	WinHeight  int  `json:"win_height"`
}

type previewConfigResponse struct {
	Configured bool              `json:"configured"`
	URL        string            `json:"url"`
	Bucket     string            `json:"bucket"`
	HasSecret  bool              `json:"has_secret"`
	Active     bool              `json:"active"`
	Region     previewRegionView `json:"region"`
}

func (s *Server) buildPreviewState() previewConfigResponse {
	res := previewConfigResponse{
		Bucket: preview.DefaultBucket,
	}
	if s.deps.PreviewStore != nil && s.deps.PreviewStore.Configured() {
		if cfg, err := s.deps.PreviewStore.Load(); err == nil {
			res.Configured = true
			res.URL = cfg.URL
			res.Bucket = cfg.Bucket
			res.HasSecret = cfg.SecretKey != ""
		}
	}
	if s.deps.Controls != nil {
		st := s.deps.Controls.Snapshot()
		res.Active = st.PreviewEnabled
	} else if s.deps.PreviewManager != nil {
		res.Active = s.deps.PreviewManager.ActiveURL() != ""
	}
	if reg, ok := s.deps.RegionStore.Current(); ok {
		res.Region = previewRegionView{
			Configured: true,
			X:          reg.X,
			Y:          reg.Y,
			Width:      reg.Width,
			Height:     reg.Height,
			WinWidth:   reg.WinWidth,
			WinHeight:  reg.WinHeight,
		}
	}
	return res
}

func (s *Server) handleGetPreviewConfig(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.buildPreviewState())
}

type previewConfigRequest struct {
	URL       string `json:"url"`
	SecretKey string `json:"secret_key"`
	Bucket    string `json:"bucket"`
}

func (s *Server) handlePostPreviewConfig(w http.ResponseWriter, r *http.Request) {
	if s.deps.PreviewStore == nil {
		writeError(w, http.StatusBadRequest, "preview credential store is unavailable")
		return
	}
	var req previewConfigRequest
	dec := json.NewDecoder(io.LimitReader(r.Body, 16*1024))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid Supabase payload: "+err.Error())
		return
	}

	secret := strings.TrimSpace(req.SecretKey)
	if secret == "" && s.deps.PreviewStore.Configured() {
		if existing, err := s.deps.PreviewStore.Load(); err == nil {
			secret = existing.SecretKey
		}
	}
	bucket := strings.TrimSpace(req.Bucket)
	if bucket == "" {
		bucket = preview.DefaultBucket
	}

	cfg := preview.Config{
		URL:       strings.TrimSpace(req.URL),
		SecretKey: secret,
		Bucket:    bucket,
	}
	if err := cfg.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	info, err := s.checkBucket(ctx, cfg)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Could not connect to Supabase Storage: "+err.Error())
		return
	}
	if !info.Public {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("Bucket %q has public = false. Run scripts/supabase-preview.sql (or set public = true with zero storage.objects policies) so Discord can load short preview URLs.", info.ID))
		return
	}

	if err := s.deps.PreviewStore.Save(cfg); err != nil {
		writeError(w, http.StatusInternalServerError, "Could not save Supabase credentials: "+err.Error())
		return
	}
	if s.deps.Controls != nil {
		s.deps.Controls.SetPreviewConfigured(true)
	}
	writeJSON(w, http.StatusOK, s.buildPreviewState())
}

func (s *Server) checkBucket(ctx context.Context, cfg preview.Config) (preview.BucketInfo, error) {
	if s.deps.CheckSupabase != nil {
		return s.deps.CheckSupabase(ctx, cfg)
	}
	client, err := preview.NewClient(cfg)
	if err != nil {
		return preview.BucketInfo{}, err
	}
	return client.CheckBucket(ctx)
}

func (s *Server) handleDeletePreviewConfig(w http.ResponseWriter, r *http.Request) {
	if s.deps.PreviewManager != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		_ = s.deps.PreviewManager.Clear(ctx)
		cancel()
	}
	if s.deps.Controls != nil {
		s.deps.Controls.SetPreviewEnabled(false)
	}
	if err := s.deps.PreviewStore.Forget(); err != nil {
		writeError(w, http.StatusInternalServerError, "Could not remove saved Supabase credentials: "+err.Error())
		return
	}
	if s.deps.Controls != nil {
		s.deps.Controls.SetPreviewConfigured(false)
	}
	writeJSON(w, http.StatusOK, s.buildPreviewState())
}

func (s *Server) handlePreviewSnapshot(w http.ResponseWriter, _ *http.Request) {
	if s.deps.CaptureWindow == nil {
		writeError(w, http.StatusNotImplemented, "Paint window snapshot capture is unavailable on this platform")
		return
	}
	jpegBytes, winW, winH, err := s.deps.CaptureWindow()
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"image_data_url": "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(jpegBytes),
		"win_width":      winW,
		"win_height":     winH,
	})
}

func (s *Server) handlePostPreviewRegion(w http.ResponseWriter, r *http.Request) {
	if s.deps.RegionStore == nil {
		writeError(w, http.StatusBadRequest, "canvas region store is unavailable")
		return
	}
	var reg preview.Region
	dec := json.NewDecoder(io.LimitReader(r.Body, 8*1024))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&reg); err != nil {
		writeError(w, http.StatusBadRequest, "invalid Canvas Area bounds: "+err.Error())
		return
	}
	if err := s.deps.RegionStore.Save(reg); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s.buildPreviewState())
}

func (s *Server) handleDeletePreviewRegion(w http.ResponseWriter, _ *http.Request) {
	if err := s.deps.RegionStore.Forget(); err != nil {
		writeError(w, http.StatusInternalServerError, "Could not forget Canvas Area: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s.buildPreviewState())
}

func (s *Server) handlePostPreviewUpload(w http.ResponseWriter, r *http.Request) {
	if s.deps.PreviewStore == nil || !s.deps.PreviewStore.Configured() {
		writeError(w, http.StatusBadRequest, "Configure and save BYO Supabase credentials before uploading a Canvas Preview.")
		return
	}
	if s.deps.PreviewManager == nil || s.deps.CaptureForUpload == nil {
		writeError(w, http.StatusBadRequest, "Discord publishing must be enabled before uploading a Canvas Preview.")
		return
	}
	pngBytes, err := s.deps.CaptureForUpload()
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	n, err := s.deps.PreviewManager.Upload(ctx, pngBytes)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Could not upload canvas preview: "+err.Error())
		return
	}
	if s.deps.Controls != nil {
		s.deps.Controls.SetPreviewEnabled(true)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"uploaded": true,
		"bytes":    n,
	})
}

func (s *Server) handlePostPreviewRemove(w http.ResponseWriter, r *http.Request) {
	if s.deps.PreviewManager != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		err := s.deps.PreviewManager.Clear(ctx)
		cancel()
		if err != nil {
			writeError(w, http.StatusBadRequest, "Could not remove canvas preview from Supabase: "+err.Error())
			return
		}
	}
	if s.deps.Controls != nil {
		s.deps.Controls.SetPreviewEnabled(false)
	}
	writeJSON(w, http.StatusOK, map[string]any{"removed": true})
}

func activityLabel(s app.Status) string {
	switch {
	case s.Paused:
		return "Paused"
	case s.State == monitor.StateCSPClosed:
		return "Waiting for Clip Studio"
	case s.State == monitor.StateMainMenu:
		return "Main menu"
	case s.State == monitor.StateCSPWorkspace:
		return "Workspace"
	case s.State == monitor.StateBackground:
		return "In background"
	case s.State == monitor.StateDrawing:
		return "Drawing"
	case s.State == monitor.StateIdle:
		return "Idle"
	default:
		return "No confirmed canvas"
	}
}

func connectionLabel(s app.Status) string {
	switch {
	case !s.Discord:
		return "Discord off"
	case s.ClearFailed:
		return "Discord clear unconfirmed"
	case s.Connected && (s.Hidden || s.Paused):
		return "Hiding activity…"
	case s.Hidden || s.Paused:
		return "Discord hidden"
	case s.Connected:
		return "Discord connected"
	case s.State == monitor.StateCSPClosed:
		return "Discord on standby"
	default:
		return "Waiting for Discord"
	}
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}
