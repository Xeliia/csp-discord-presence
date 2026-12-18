package preview

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRegionValidation(t *testing.T) {
	valid := Region{X: 100, Y: 80, Width: 800, Height: 600, WinWidth: 1920, WinHeight: 1080}
	if !valid.Valid() {
		t.Fatal("expected valid region")
	}

	bad := []Region{
		{X: 10, Y: 10, Width: 32, Height: 200, WinWidth: 1920, WinHeight: 1080},
		{X: -1, Y: 10, Width: 200, Height: 200, WinWidth: 1920, WinHeight: 1080},
		{X: 1800, Y: 10, Width: 200, Height: 200, WinWidth: 1920, WinHeight: 1080},
		{X: 10, Y: 10, Width: 200, Height: 200, WinWidth: 200, WinHeight: 200},
	}
	for idx, r := range bad {
		if r.Valid() {
			t.Fatalf("case %d unexpectedly valid: %+v", idx, r)
		}
	}
}

func TestRegionStoreLifecycle(t *testing.T) {
	dir := t.TempDir()
	s := OpenRegionStore(dir)
	if s.Configured() {
		t.Fatal("new region store should not be configured")
	}

	r := Region{X: 250, Y: 120, Width: 1000, Height: 700, WinWidth: 1920, WinHeight: 1080}
	if err := s.Save(r); err != nil {
		t.Fatalf("Save failed: %v", err)
	}
	if !s.Configured() {
		t.Fatal("expected Configured after Save")
	}

	reopened := OpenRegionStore(dir)
	got, ok := reopened.Current()
	if !ok || got != r {
		t.Fatalf("Current = %+v, %v, want %+v", got, ok, r)
	}

	if err := reopened.Forget(); err != nil {
		t.Fatalf("Forget failed: %v", err)
	}
	if reopened.Configured() {
		t.Fatal("expected unconfigured after Forget")
	}
	if _, err := os.Stat(filepath.Join(dir, "preview-region.json")); !os.IsNotExist(err) {
		t.Fatalf("expected file removed, stat err = %v", err)
	}
}
