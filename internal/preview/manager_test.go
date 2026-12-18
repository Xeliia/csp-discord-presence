package preview

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"testing"
)

type fakeStorage struct {
	uploads int
	deletes []string
	failUp  error
}

func (f *fakeStorage) UploadPNG(_ context.Context, _ []byte) (string, error) {
	if f.failUp != nil {
		return "", f.failUp
	}
	f.uploads++
	return fmt.Sprintf("obj%d.png", f.uploads), nil
}

func (f *fakeStorage) PublicURL(obj string) (string, error) {
	return "https://example.supabase.co/storage/v1/object/public/csp-previews/" + obj, nil
}

func (f *fakeStorage) Delete(_ context.Context, obj string) error {
	f.deletes = append(f.deletes, obj)
	return nil
}

func setupManagerFixture(t *testing.T, storage *fakeStorage) (*Manager, *Store) {
	t.Helper()
	store := OpenStore(t.TempDir())
	if err := store.Save(Config{URL: "https://example.supabase.co", SecretKey: "sb_secret_test"}); err != nil {
		t.Fatal(err)
	}
	mgr := &Manager{
		Store:     store,
		NewClient: func(Config) (StorageClient, error) { return storage, nil },
		Log:       slog.New(slog.DiscardHandler),
	}
	return mgr, store
}

func TestManagerOnDemandLifecycle(t *testing.T) {
	storage := &fakeStorage{}
	mgr, store := setupManagerFixture(t, storage)
	ctx := context.Background()

	if mgr.ActiveURL() != "" {
		t.Fatal("expected empty active URL initially")
	}

	png1, err := SyntheticPNG()
	if err != nil {
		t.Fatal(err)
	}
	n, err := mgr.Upload(ctx, png1)
	if err != nil || n != len(png1) || storage.uploads != 1 {
		t.Fatalf("first Upload failed: n=%d err=%v uploads=%d", n, err, storage.uploads)
	}
	u1 := mgr.ActiveURL()
	if u1 == "" {
		t.Fatal("expected active URL after Upload")
	}
	if pending, err := store.LoadPending(); err != nil || pending != "obj1.png" {
		t.Fatalf("expected pending obj1.png, got %q, %v", pending, err)
	}

	// Second manual upload replaces the first and deletes obj1.png.
	if _, err := mgr.Upload(ctx, png1); err != nil {
		t.Fatalf("second Upload failed: %v", err)
	}
	u2 := mgr.ActiveURL()
	if u2 == "" || u2 == u1 || len(storage.deletes) != 1 || storage.deletes[0] != "obj1.png" {
		t.Fatalf("second upload did not replace cleanly: u2=%q deletes=%v", u2, storage.deletes)
	}
	if pending, err := store.LoadPending(); err != nil || pending != "obj2.png" {
		t.Fatalf("expected pending obj2.png, got %q, %v", pending, err)
	}

	// Failed upload preserves existing active preview.
	storage.failUp = errors.New("network error")
	if _, err := mgr.Upload(ctx, png1); err == nil {
		t.Fatal("expected Upload error")
	}
	if mgr.ActiveURL() != u2 {
		t.Fatalf("failed upload should preserve active preview %q, got %q", u2, mgr.ActiveURL())
	}

	// Clear deletes obj2.png and clears pending marker.
	if err := mgr.Clear(ctx); err != nil {
		t.Fatalf("Clear failed: %v", err)
	}
	if mgr.ActiveURL() != "" || len(storage.deletes) != 2 || storage.deletes[1] != "obj2.png" {
		t.Fatalf("Clear did not reset and delete: url=%q deletes=%v", mgr.ActiveURL(), storage.deletes)
	}
	if pending, err := store.LoadPending(); err != nil || pending != "" {
		t.Fatalf("expected cleared pending after Clear, got %q, %v", pending, err)
	}
}
