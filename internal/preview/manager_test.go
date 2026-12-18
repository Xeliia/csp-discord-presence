package preview

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"testing"

	"github.com/Xeliia/csp-discord-presence/internal/monitor"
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

func setupManagerFixture(t *testing.T, storage *fakeStorage, capture func(uintptr, string) ([]byte, error)) (*Manager, *Store) {
	t.Helper()
	store := OpenStore(t.TempDir())
	if err := store.Save(Config{URL: "https://example.supabase.co", SecretKey: "sb_secret_test"}); err != nil {
		t.Fatal(err)
	}
	mgr := &Manager{
		Store:     store,
		Capture:   capture,
		NewClient: func(Config) (StorageClient, error) { return storage, nil },
		Log:       slog.New(slog.DiscardHandler),
	}
	return mgr, store
}

func TestManagerSingleSnapshotLifecycle(t *testing.T) {
	storage := &fakeStorage{}
	captures := 0
	mgr, store := setupManagerFixture(t, storage, func(uintptr, string) ([]byte, error) {
		captures++
		return SyntheticPNG()
	})
	ctx := context.Background()

	// 1. Entering canvas A uploads once.
	u1 := mgr.Sync(ctx, true, monitor.StateDrawing, "A", 42, "title-ocr")
	if u1 == "" || captures != 1 || storage.uploads != 1 {
		t.Fatalf("expected single upload on entry, got url=%q captures=%d uploads=%d", u1, captures, storage.uploads)
	}
	if pending, err := store.LoadPending(); err != nil || pending != "obj1.png" {
		t.Fatalf("expected pending obj1.png, got %q, %v", pending, err)
	}

	// 2. Drawing -> Background -> Idle -> Drawing on same canvas freezes snapshot.
	for _, st := range []monitor.ActivityState{monitor.StateDrawing, monitor.StateBackground, monitor.StateIdle, monitor.StateDrawing} {
		if got := mgr.Sync(ctx, true, st, "A", 42, "title-ocr"); got != u1 {
			t.Fatalf("state %s changed preview url from %q to %q", st, u1, got)
		}
	}
	if captures != 1 || storage.uploads != 1 {
		t.Fatalf("expected frozen snapshot during visit, got captures=%d uploads=%d", captures, storage.uploads)
	}

	// 3. Switching to canvas B deletes obj1.png and captures fresh obj2.png.
	u2 := mgr.Sync(ctx, true, monitor.StateDrawing, "B", 42, "title-ocr")
	if u2 == "" || u2 == u1 || len(storage.deletes) != 1 || storage.deletes[0] != "obj1.png" {
		t.Fatalf("canvas switch did not delete old or upload new: u2=%q deletes=%v", u2, storage.deletes)
	}

	// 4. Leaving to workspace deletes obj2.png and clears pending marker.
	if got := mgr.Sync(ctx, true, monitor.StateCSPWorkspace, "", 0, ""); got != "" {
		t.Fatalf("expected empty URL in workspace, got %q", got)
	}
	if len(storage.deletes) != 2 || storage.deletes[1] != "obj2.png" {
		t.Fatalf("workspace exit did not delete obj2.png: %v", storage.deletes)
	}
	if pending, err := store.LoadPending(); err != nil || pending != "" {
		t.Fatalf("expected cleared pending after exit, got %q, %v", pending, err)
	}

	// 5. Re-entering canvas A captures a new snapshot.
	u3 := mgr.Sync(ctx, true, monitor.StateDrawing, "A", 42, "title-ocr")
	if u3 == "" || u3 == u1 || storage.uploads != 3 {
		t.Fatalf("expected fresh snapshot on re-entry, got u3=%q uploads=%d", u3, storage.uploads)
	}

	// 6. Disabling preview deletes active object.
	if got := mgr.Sync(ctx, false, monitor.StateDrawing, "A", 42, "title-ocr"); got != "" {
		t.Fatalf("expected empty URL when disabled, got %q", got)
	}
	if len(storage.deletes) != 3 || storage.deletes[2] != "obj3.png" {
		t.Fatalf("disable did not delete obj3.png: %v", storage.deletes)
	}
}

func TestManagerOccludedRetryAndErrorNoSpam(t *testing.T) {
	storage := &fakeStorage{}
	attempts := 0
	mgr, _ := setupManagerFixture(t, storage, func(uintptr, string) ([]byte, error) {
		attempts++
		if attempts == 1 {
			return nil, ErrWindowOccluded
		}
		return nil, errors.New("not calibrated")
	})
	ctx := context.Background()

	// Occluded first attempt should allow retry on next poll.
	if got := mgr.Sync(ctx, true, monitor.StateDrawing, "A", 42, "title-ocr"); got != "" {
		t.Fatal("expected empty URL when occluded")
	}
	// Second attempt fails with non-occluded error; third poll must NOT retry again during same visit.
	if got := mgr.Sync(ctx, true, monitor.StateDrawing, "A", 42, "title-ocr"); got != "" {
		t.Fatal("expected empty URL on capture error")
	}
	if got := mgr.Sync(ctx, true, monitor.StateDrawing, "A", 42, "title-ocr"); got != "" {
		t.Fatal("expected empty URL on subsequent poll")
	}
	if attempts != 2 {
		t.Fatalf("expected occlusion retry + single terminal failure, got %d attempts", attempts)
	}

	// Upload failure also stops retrying for the rest of the visit.
	storage.failUp = errors.New("network error")
	upAttempts := 0
	mgr2, _ := setupManagerFixture(t, storage, func(uintptr, string) ([]byte, error) {
		upAttempts++
		return SyntheticPNG()
	})
	mgr2.Sync(ctx, true, monitor.StateDrawing, "C", 42, "window")
	mgr2.Sync(ctx, true, monitor.StateDrawing, "C", 42, "window")
	if upAttempts != 1 {
		t.Fatalf("expected 1 capture/upload attempt after upload failure, got %d", upAttempts)
	}
}
