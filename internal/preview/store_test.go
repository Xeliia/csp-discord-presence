package preview

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestStoreLifecycle(t *testing.T) {
	dir := t.TempDir()
	s := OpenStore(dir)
	if s.Configured() {
		t.Fatal("new store should not be configured")
	}

	cfg := Config{
		URL:       "https://example.supabase.co/",
		SecretKey: "sb_secret_unit_test",
	}
	if err := s.Save(cfg); err != nil {
		t.Fatalf("Save failed: %v", err)
	}
	if !s.Configured() {
		t.Fatal("store should be configured after Save")
	}

	reopened := OpenStore(dir)
	if !reopened.Configured() {
		t.Fatal("reopened store should be configured")
	}
	got, err := reopened.Load()
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if got.URL != "https://example.supabase.co" || got.SecretKey != "sb_secret_unit_test" || got.Bucket != DefaultBucket {
		t.Fatalf("unexpected loaded config: %+v", got)
	}

	if err := reopened.Forget(); err != nil {
		t.Fatalf("Forget failed: %v", err)
	}
	if reopened.Configured() {
		t.Fatal("store should not be configured after Forget")
	}
	if _, err := reopened.Load(); !os.IsNotExist(err) {
		t.Fatalf("expected IsNotExist after Forget, got %v", err)
	}
}

func TestStoreRejectsCorruptFile(t *testing.T) {
	dir := t.TempDir()
	credPath := filepath.Join(dir, "preview-supabase.json")
	if err := os.WriteFile(credPath, []byte("{bad-json"), 0600); err != nil {
		t.Fatal(err)
	}
	s := OpenStore(dir)
	if s.Configured() {
		t.Fatal("corrupt store should not report configured")
	}
	if _, err := s.Load(); err == nil {
		t.Fatal("expected Load error on corrupt file")
	}
}

func TestPendingLifecycleAndCleanup(t *testing.T) {
	dir := t.TempDir()
	s := OpenStore(dir)

	if err := s.RecordPending("0123456789abcdef0123456789abcdef.png"); err != nil {
		t.Fatalf("RecordPending failed: %v", err)
	}
	obj, err := s.LoadPending()
	if err != nil || obj != "0123456789abcdef0123456789abcdef.png" {
		t.Fatalf("LoadPending = %q, %v", obj, err)
	}

	// Without saved credentials, CleanupPending clears stale pending state cleanly.
	if err := s.CleanupPending(context.Background()); err != nil {
		t.Fatalf("CleanupPending without creds failed: %v", err)
	}
	if obj, err := s.LoadPending(); err != nil || obj != "" {
		t.Fatalf("expected empty pending after cleanup, got %q, %v", obj, err)
	}

	// Verify HTTP DELETE path against a test server + ClearPending.
	var deleted string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			deleted = r.URL.Path
			w.WriteHeader(http.StatusOK)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	const objName = "abcdef0123456789abcdef0123456789.png"
	if err := s.RecordPending(objName); err != nil {
		t.Fatal(err)
	}
	c := newTestClient(srv, "sb_secret_test", DefaultBucket)
	if err := c.Delete(context.Background(), objName); err != nil {
		t.Fatal(err)
	}
	if deleted != "/storage/v1/object/csp-previews/"+objName {
		t.Fatalf("unexpected DELETE path %q", deleted)
	}
	if err := s.ClearPending(); err != nil {
		t.Fatal(err)
	}
	if obj, err := s.LoadPending(); err != nil || obj != "" {
		t.Fatalf("expected empty pending after ClearPending, got %q, %v", obj, err)
	}
}
