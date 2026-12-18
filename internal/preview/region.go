package preview

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Region stores a calibrated docked canvas area relative to Paint's main window.
type Region struct {
	X         int `json:"x"`
	Y         int `json:"y"`
	Width     int `json:"width"`
	Height    int `json:"height"`
	WinWidth  int `json:"win_width"`
	WinHeight int `json:"win_height"`
}

// Valid checks that the calibrated canvas region fits cleanly inside Paint's window.
func (r Region) Valid() bool {
	return r.WinWidth >= 320 && r.WinHeight >= 200 &&
		r.Width >= 64 && r.Height >= 64 &&
		r.X >= 0 && r.Y >= 0 &&
		r.X+r.Width <= r.WinWidth &&
		r.Y+r.Height <= r.WinHeight
}

// RegionStore persists the user-calibrated docked canvas bounds locally.
type RegionStore struct {
	mu         sync.RWMutex
	path       string
	region     Region
	configured bool
}

// OpenRegionStore loads any saved canvas region from dir/preview-region.json.
func OpenRegionStore(dir string) *RegionStore {
	if strings.TrimSpace(dir) == "" {
		return nil
	}
	s := &RegionStore{path: filepath.Join(dir, "preview-region.json")}
	data, err := os.ReadFile(s.path)
	if err == nil {
		var r Region
		if json.Unmarshal(data, &r) == nil && r.Valid() {
			s.region, s.configured = r, true
		}
	}
	return s
}

func (s *RegionStore) Configured() bool {
	if s == nil {
		return false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.configured
}

func (s *RegionStore) Current() (Region, bool) {
	if s == nil {
		return Region{}, false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.region, s.configured
}

func (s *RegionStore) Save(r Region) error {
	if s == nil || s.path == "" {
		return errors.New("canvas region store unavailable")
	}
	if !r.Valid() {
		return errors.New("invalid canvas area bounds (at least 64x64 inside Paint)")
	}
	data, err := json.Marshal(r)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := writeAtomic(s.path, data); err != nil {
		return err
	}
	s.region, s.configured = r, true
	return nil
}

func (s *RegionStore) Forget() error {
	if s == nil || s.path == "" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.Remove(s.path); err != nil && !os.IsNotExist(err) {
		return err
	}
	s.region, s.configured = Region{}, false
	return nil
}
