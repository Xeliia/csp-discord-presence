package preview

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/Xeliia/csp-discord-presence/internal/monitor"
)

var (
	ErrRegionNotConfigured = errors.New("docked canvas area is not set up")
	ErrWindowMismatch      = errors.New("Paint window size changed since Canvas Area setup")
	ErrWindowOccluded      = errors.New("Paint canvas is covered by another window")
)

// StorageClient is the subset of Client needed by Manager.
type StorageClient interface {
	UploadPNG(ctx context.Context, pngData []byte) (string, error)
	PublicURL(objectPath string) (string, error)
	Delete(ctx context.Context, objectPath string) error
}

// Manager implements the single-snapshot-per-canvas-visit upload and cleanup lifecycle.
type Manager struct {
	Store     *Store
	Capture   func(hwnd uintptr, source string) ([]byte, error)
	NewClient func(Config) (StorageClient, error)
	Log       *slog.Logger

	mu         sync.Mutex
	activeKey  string
	attempted  bool
	objectPath string
	publicURL  string
	activeCfg  Config
}

// Sync returns the active Canvas Preview URL for the current state/canvas, or ""
// when Canvas Preview should fall back to the default static logo.
func (m *Manager) Sync(ctx context.Context, enabled bool, state monitor.ActivityState, canvasKey string, hwnd uintptr, source string) string {
	if m == nil {
		return ""
	}
	if !enabled || canvasKey == "" || !previewVisibleState(state) {
		m.Clear(ctx)
		return ""
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	if canvasKey != m.activeKey {
		m.clearLocked(ctx)
		m.activeKey = canvasKey
		m.attempted = false
	}
	if m.publicURL != "" {
		return m.publicURL
	}
	if state != monitor.StateDrawing || m.attempted {
		return ""
	}
	if m.Store == nil || m.Capture == nil {
		m.attempted = true
		return ""
	}

	cfg, err := m.Store.Load()
	if err != nil {
		m.attempted = true
		m.warn("Canvas Preview credentials unavailable", "error", err)
		return ""
	}

	pngData, err := m.Capture(hwnd, source)
	if errors.Is(err, ErrWindowOccluded) {
		return ""
	}
	if err != nil {
		m.attempted = true
		m.warn("Canvas Preview capture skipped", "reason", err)
		return ""
	}

	m.attempted = true
	client, err := m.createClient(cfg)
	if err != nil {
		m.warn("Canvas Preview client error", "error", err)
		return ""
	}

	baseCtx := ctx
	if baseCtx == nil {
		baseCtx = context.Background()
	}
	uploadCtx, cancel := context.WithTimeout(baseCtx, 15*time.Second)
	defer cancel()

	obj, err := client.UploadPNG(uploadCtx, pngData)
	if err != nil {
		m.warn("Canvas Preview upload failed", "error", err)
		return ""
	}
	publicURL, err := client.PublicURL(obj)
	if err != nil {
		delCtx, delCancel := context.WithTimeout(context.Background(), 10*time.Second)
		_ = client.Delete(delCtx, obj)
		delCancel()
		m.warn("Canvas Preview URL error", "error", err)
		return ""
	}
	if err := m.Store.RecordPending(obj); err != nil {
		m.warn("could not record preview cleanup state", "error", err)
	}

	m.objectPath = obj
	m.publicURL = publicURL
	m.activeCfg = cfg
	m.info("Canvas Preview snapshot uploaded", "bytes", len(pngData))
	return m.publicURL
}

// Clear deletes any active Canvas Preview object from Supabase and resets visit state.
func (m *Manager) Clear(ctx context.Context) {
	if m == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.clearLocked(ctx)
}

func (m *Manager) clearLocked(ctx context.Context) {
	obj := m.objectPath
	cfg := m.activeCfg
	m.activeKey = ""
	m.attempted = false
	m.objectPath = ""
	m.publicURL = ""
	m.activeCfg = Config{}
	if obj == "" {
		return
	}

	baseCtx := context.Background()
	if ctx != nil {
		baseCtx = context.WithoutCancel(ctx)
	}
	delCtx, cancel := context.WithTimeout(baseCtx, 10*time.Second)
	defer cancel()

	client, err := m.createClient(cfg)
	if err != nil {
		m.warn("could not delete Canvas Preview object", "error", err)
		return
	}
	if err := client.Delete(delCtx, obj); err != nil {
		m.warn("could not delete Canvas Preview object", "error", err)
		return
	}
	if m.Store != nil {
		if err := m.Store.ClearPending(); err != nil {
			m.warn("could not clear preview pending marker", "error", err)
		}
	}
	m.info("Canvas Preview deleted")
}

func (m *Manager) createClient(cfg Config) (StorageClient, error) {
	if m.NewClient != nil {
		return m.NewClient(cfg)
	}
	return NewClient(cfg)
}

func (m *Manager) info(msg string, args ...any) {
	if m.Log != nil {
		m.Log.Info(msg, args...)
	}
}

func (m *Manager) warn(msg string, args ...any) {
	if m.Log != nil {
		m.Log.Warn(msg, args...)
	}
}

func previewVisibleState(state monitor.ActivityState) bool {
	return state == monitor.StateDrawing || state == monitor.StateBackground || state == monitor.StateIdle
}
