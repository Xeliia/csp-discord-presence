package preview

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Store persists private BYO Supabase Storage credentials and tracks any active
// uploaded object so a crashed session can clean it up on the next startup.
type Store struct {
	mu          sync.RWMutex
	credPath    string
	pendingPath string
	configured  bool
}

// OpenStore opens the per-user credential and pending-cleanup store under dir.
func OpenStore(dir string) *Store {
	if strings.TrimSpace(dir) == "" {
		return nil
	}
	return NewStore(
		filepath.Join(dir, "preview-supabase.json"),
		filepath.Join(dir, "preview-pending.json"),
	)
}

// NewStore opens a Store backed by credPath and pendingPath.
func NewStore(credPath, pendingPath string) *Store {
	s := &Store{
		credPath:    credPath,
		pendingPath: pendingPath,
	}
	if _, err := s.Load(); err == nil {
		s.configured = true
	}
	return s
}

// Configured reports whether valid saved Supabase credentials are currently stored.
func (s *Store) Configured() bool {
	if s == nil {
		return false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.configured
}

// Load reads and validates the saved Supabase Config.
func (s *Store) Load() (Config, error) {
	if s == nil {
		return Config{}, errors.New("preview store is unavailable")
	}
	s.mu.RLock()
	credPath := s.credPath
	s.mu.RUnlock()

	if credPath == "" {
		return Config{}, errors.New("preview credential storage is unavailable")
	}
	raw, err := os.ReadFile(credPath)
	if err != nil {
		return Config{}, err
	}
	var cfg Config
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return Config{}, errors.New("saved Supabase credentials are invalid")
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// Save validates and atomically writes cfg to disk with private file permissions.
func (s *Store) Save(cfg Config) error {
	if s == nil {
		return errors.New("preview store is unavailable")
	}
	if err := cfg.Validate(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.credPath == "" {
		return errors.New("preview credential storage is unavailable")
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	if err := writeAtomic(s.credPath, raw); err != nil {
		return err
	}
	s.configured = true
	return nil
}

// Forget removes saved credentials from disk and marks the store unconfigured.
func (s *Store) Forget() error {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.credPath != "" {
		if err := os.Remove(s.credPath); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	s.configured = false
	return nil
}

type pendingState struct {
	Object string `json:"object"`
}

// RecordPending persists the currently uploaded object path for crash recovery.
func (s *Store) RecordPending(objectPath string) error {
	if s == nil || s.pendingPath == "" {
		return nil
	}
	if _, err := escapeObjectPath(objectPath); err != nil {
		return err
	}
	data, err := json.Marshal(pendingState{Object: objectPath})
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return writeAtomic(s.pendingPath, data)
}

// LoadPending returns any recorded leftover object path, or "" if none exists.
func (s *Store) LoadPending() (string, error) {
	if s == nil || s.pendingPath == "" {
		return "", nil
	}
	s.mu.RLock()
	pendingPath := s.pendingPath
	s.mu.RUnlock()

	data, err := os.ReadFile(pendingPath)
	if os.IsNotExist(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	var state pendingState
	if err := json.Unmarshal(data, &state); err != nil {
		return "", err
	}
	return strings.TrimSpace(state.Object), nil
}

// ClearPending removes the crash-recovery pending file.
func (s *Store) ClearPending() error {
	if s == nil || s.pendingPath == "" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.Remove(s.pendingPath); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// CleanupPending deletes any leftover thumbnail recorded before an unexpected exit.
func (s *Store) CleanupPending(ctx context.Context) error {
	if s == nil {
		return nil
	}
	obj, err := s.LoadPending()
	if err != nil {
		return err
	}
	if obj == "" {
		return nil
	}
	cfg, err := s.Load()
	if os.IsNotExist(err) {
		return s.ClearPending()
	}
	if err != nil {
		return err
	}
	client, err := NewClient(cfg)
	if err != nil {
		return err
	}
	if err := client.Delete(ctx, obj); err != nil {
		return err
	}
	return s.ClearPending()
}

func writeAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(0600); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}
