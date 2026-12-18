package preview

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"
)

var (
	ErrRegionNotConfigured = errors.New("docked canvas area is not set up (choose Set up Canvas Area in the tray menu)")
	ErrWindowMismatch      = errors.New("Paint window size changed since Canvas Area setup")
	ErrWindowOccluded      = errors.New("Paint canvas is covered by another window")
)

// StorageClient is the subset of Client needed by Manager.
type StorageClient interface {
	UploadPNG(ctx context.Context, pngData []byte) (string, error)
	PublicURL(objectPath string) (string, error)
	Delete(ctx context.Context, objectPath string) error
}

// Manager holds the currently shared on-demand Canvas Preview thumbnail.
type Manager struct {
	Store     *Store
	NewClient func(Config) (StorageClient, error)
	Log       *slog.Logger

	mu         sync.Mutex
	objectPath string
	publicURL  string
	activeCfg  Config
}

// Upload uploads pngData to the user's Supabase Storage bucket and makes it the
// active Discord preview image, deleting any previously active preview object.
func (m *Manager) Upload(ctx context.Context, pngData []byte) (int, error) {
	if m == nil || m.Store == nil {
		return 0, errors.New("preview store is unavailable")
	}
	cfg, err := m.Store.Load()
	if err != nil {
		return 0, err
	}
	client, err := m.createClient(cfg)
	if err != nil {
		return 0, err
	}

	baseCtx := ctx
	if baseCtx == nil {
		baseCtx = context.Background()
	}
	uploadCtx, cancel := context.WithTimeout(baseCtx, 15*time.Second)
	defer cancel()

	obj, err := client.UploadPNG(uploadCtx, pngData)
	if err != nil {
		return 0, err
	}
	publicURL, err := client.PublicURL(obj)
	if err != nil {
		delCtx, delCancel := context.WithTimeout(context.Background(), 10*time.Second)
		_ = client.Delete(delCtx, obj)
		delCancel()
		return 0, err
	}

	m.mu.Lock()
	prevObj, prevCfg := m.objectPath, m.activeCfg
	m.objectPath = obj
	m.publicURL = publicURL
	m.activeCfg = cfg
	m.mu.Unlock()

	if err := m.Store.RecordPending(obj); err != nil {
		m.warn("could not record preview cleanup state", "error", err)
	}
	if prevObj != "" && prevObj != obj {
		m.deleteObject(baseCtx, prevCfg, prevObj)
	}

	m.info("Canvas Preview uploaded", "bytes", len(pngData))
	return len(pngData), nil
}

// ActiveURL returns the currently active Supabase preview URL, or "" if none is shared.
func (m *Manager) ActiveURL() string {
	if m == nil {
		return ""
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.publicURL
}

// Clear deletes the active Canvas Preview object from Supabase and clears local state.
func (m *Manager) Clear(ctx context.Context) error {
	if m == nil {
		return nil
	}
	m.mu.Lock()
	obj := m.objectPath
	cfg := m.activeCfg
	m.objectPath = ""
	m.publicURL = ""
	m.activeCfg = Config{}
	m.mu.Unlock()

	if obj == "" {
		return nil
	}

	if err := m.deleteObject(ctx, cfg, obj); err != nil {
		m.warn("could not delete Canvas Preview object", "error", err)
		return err
	}
	if m.Store != nil {
		if err := m.Store.ClearPending(); err != nil {
			m.warn("could not clear preview pending marker", "error", err)
		}
	}
	m.info("Canvas Preview removed")
	return nil
}

func (m *Manager) deleteObject(ctx context.Context, cfg Config, obj string) error {
	baseCtx := context.Background()
	if ctx != nil {
		baseCtx = context.WithoutCancel(ctx)
	}
	delCtx, cancel := context.WithTimeout(baseCtx, 10*time.Second)
	defer cancel()

	client, err := m.createClient(cfg)
	if err != nil {
		return err
	}
	return client.Delete(delCtx, obj)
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
