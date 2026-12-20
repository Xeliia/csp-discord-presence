package settingsui

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Xeliia/csp-discord-presence/internal/app"
	"github.com/Xeliia/csp-discord-presence/internal/config"
	"github.com/Xeliia/csp-discord-presence/internal/preview"
)

type fakeStorageClient struct {
	uploaded [][]byte
	deleted  []string
}

func (f *fakeStorageClient) UploadPNG(_ context.Context, pngData []byte) (string, error) {
	f.uploaded = append(f.uploaded, append([]byte(nil), pngData...))
	return "mock1234.png", nil
}

func (f *fakeStorageClient) PublicURL(objectPath string) (string, error) {
	return "https://example.supabase.co/storage/v1/object/public/csp-previews/" + objectPath, nil
}

func (f *fakeStorageClient) Delete(_ context.Context, objectPath string) error {
	f.deleted = append(f.deleted, objectPath)
	return nil
}

func startTestServer(t *testing.T) (*Server, string, *app.Controls) {
	t.Helper()
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.toml")
	ctrl := app.NewControls(true, false)
	ps := preview.OpenStore(dir)
	rs := preview.OpenRegionStore(dir)

	srv := New(Deps{
		ConfigPath:   cfgPath,
		Version:      "v0.9.1-test",
		Controls:     ctrl,
		PreviewStore: ps,
		RegionStore:  rs,
		LogoPNG:      []byte{0x89, 'P', 'N', 'G'},
		AppLogoPNG:   []byte{0x89, 'A', 'P', 'P'},
	})
	entryURL, err := srv.URL()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = srv.Close() })
	return srv, entryURL, ctrl
}

func TestAuthAndOriginGuards(t *testing.T) {
	srv, entryURL, _ := startTestServer(t)
	base := strings.Split(entryURL, "/?")[0]

	// Missing token rejected on index and API.
	resp, err := http.Get(base + "/")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 on index without token, got %d", resp.StatusCode)
	}

	resp, err = http.Get(base + "/api/status")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 on /api/status without token, got %d", resp.StatusCode)
	}

	// Valid ?token= returns HTML with injected meta token and sets HttpOnly cookie.
	resp, err = http.Get(entryURL)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !bytes.Contains(body, []byte(srv.token)) {
		t.Fatalf("expected 200 HTML with injected token, got status=%d", resp.StatusCode)
	}

	// Cross-origin request rejected even with valid token header.
	req, _ := http.NewRequest(http.MethodGet, base+"/api/status", nil)
	req.Header.Set("X-CSP-Token", srv.token)
	req.Header.Set("Origin", "https://evil.example")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for cross-origin request, got %d", resp.StatusCode)
	}
}

func TestConfigRoundTripAndActions(t *testing.T) {
	srv, entryURL, ctrl := startTestServer(t)
	base := strings.Split(entryURL, "/?")[0]

	doReq := func(method, path string, body any) *http.Response {
		t.Helper()
		var r io.Reader
		if body != nil {
			b, err := json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
			r = bytes.NewReader(b)
		}
		req, err := http.NewRequest(method, base+path, r)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("X-CSP-Token", srv.token)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}

	// Load defaults via GET /api/config.
	resp := doReq(http.MethodGet, "/api/config", nil)
	var dto configDTO
	if err := json.NewDecoder(resp.Body).Decode(&dto); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !dto.General.Tray || dto.Activity.IdleThresholdMinutes != 5 {
		t.Fatalf("unexpected default config DTO: status=%d dto=%+v", resp.StatusCode, dto)
	}

	// Save modified config via POST /api/config.
	dto.General.TitleOCR = true
	dto.Discord.ShowDocumentName = true
	dto.Discord.LogoAssetKey = "csp_logo"
	resp = doReq(http.MethodPost, "/api/config", dto)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/config failed with %d", resp.StatusCode)
	}

	loaded, err := config.Load(srv.deps.ConfigPath, true)
	if err != nil {
		t.Fatal(err)
	}
	if !loaded.General.TitleOCR || !loaded.Discord.ShowName || loaded.Discord.Logo != "csp_logo" {
		t.Fatalf("saved config mismatch: %+v", loaded)
	}

	// Reject invalid config with HTTP 400.
	dto.Activity.IdleThresholdMinutes = 0
	resp = doReq(http.MethodPost, "/api/config", dto)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid idle threshold, got %d", resp.StatusCode)
	}

	// Actions toggle Controls state.
	resp = doReq(http.MethodPost, "/api/actions/hide", nil)
	resp.Body.Close()
	if !ctrl.Snapshot().Hidden {
		t.Fatal("expected hide action to set Hidden=true")
	}
	resp = doReq(http.MethodPost, "/api/actions/pause", nil)
	resp.Body.Close()
	if !ctrl.Snapshot().Paused {
		t.Fatal("expected pause action to set Paused=true")
	}
}

func TestAppLogoAndPreviewWorkflowAPI(t *testing.T) {
	dir := t.TempDir()
	ctrl := app.NewControls(true, false)
	ps := preview.OpenStore(dir)
	rs := preview.OpenRegionStore(dir)
	storage := &fakeStorageClient{}
	pm := &preview.Manager{
		Store: ps,
		NewClient: func(preview.Config) (preview.StorageClient, error) {
			return storage, nil
		},
	}

	bucketPublic := false
	srv := New(Deps{
		Version:        "v0.9.1-test",
		Controls:       ctrl,
		PreviewStore:   ps,
		RegionStore:    rs,
		PreviewManager: pm,
		LogoPNG:        []byte{0x89, 'P', 'N', 'G'},
		AppLogoPNG:     []byte{0x89, 'A', 'P', 'P'},
		CheckSupabase: func(_ context.Context, cfg preview.Config) (preview.BucketInfo, error) {
			if cfg.SecretKey == "bad_secret" {
				return preview.BucketInfo{}, errors.New("unauthorized")
			}
			return preview.BucketInfo{ID: cfg.Bucket, Public: bucketPublic}, nil
		},
		CaptureWindow: func() ([]byte, int, int, error) {
			return []byte{0xff, 0xd8, 0xff, 0xd9}, 1920, 1080, nil
		},
		CaptureForUpload: func() ([]byte, error) {
			return []byte{0x89, 'P', 'N', 'G', 1, 2, 3}, nil
		},
	})
	entryURL, err := srv.URL()
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	base := strings.Split(entryURL, "/?")[0]

	doReq := func(method, path string, body any) (*http.Response, []byte) {
		t.Helper()
		var r io.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			r = bytes.NewReader(b)
		}
		req, _ := http.NewRequest(method, base+path, r)
		req.Header.Set("X-CSP-Token", srv.token)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		return resp, raw
	}

	// App logo endpoint serves AppLogoPNG.
	resp, raw := doReq(http.MethodGet, "/app-logo.png", nil)
	if resp.StatusCode != http.StatusOK || !bytes.Equal(raw, []byte{0x89, 'A', 'P', 'P'}) {
		t.Fatalf("unexpected /app-logo.png response: status=%d len=%d", resp.StatusCode, len(raw))
	}

	// Non-public Supabase bucket is rejected cleanly.
	resp, _ = doReq(http.MethodPost, "/api/preview/config", map[string]string{
		"url":        "https://proj.supabase.co",
		"secret_key": "sb_secret_supersecret",
		"bucket":     "csp-previews",
	})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for non-public bucket, got %d", resp.StatusCode)
	}

	// Public bucket succeeds and GET /api/preview/config NEVER leaks SecretKey.
	bucketPublic = true
	resp, raw = doReq(http.MethodPost, "/api/preview/config", map[string]string{
		"url":        "https://proj.supabase.co",
		"secret_key": "sb_secret_supersecret",
		"bucket":     "csp-previews",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 saving valid Supabase config, got %d: %s", resp.StatusCode, raw)
	}
	if bytes.Contains(raw, []byte("sb_secret_supersecret")) {
		t.Fatal("preview config response leaked secret key")
	}
	if !ctrl.Snapshot().PreviewConfigured {
		t.Fatal("expected PreviewConfigured=true after save")
	}

	// Updating bucket with blank secret_key preserves existing secret.
	resp, _ = doReq(http.MethodPost, "/api/preview/config", map[string]string{
		"url":        "https://proj.supabase.co",
		"secret_key": "",
		"bucket":     "custom-bucket",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 updating bucket without re-entering secret, got %d", resp.StatusCode)
	}
	savedCfg, err := ps.Load()
	if err != nil || savedCfg.SecretKey != "sb_secret_supersecret" || savedCfg.Bucket != "custom-bucket" {
		t.Fatalf("saved Supabase config mismatch: %+v err=%v", savedCfg, err)
	}

	// Snapshot returns data:image/jpeg base64 URL and dimensions.
	resp, raw = doReq(http.MethodPost, "/api/preview/snapshot", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("snapshot failed: %d %s", resp.StatusCode, raw)
	}
	var snapRes struct {
		ImageDataURL string `json:"image_data_url"`
		WinWidth     int    `json:"win_width"`
		WinHeight    int    `json:"win_height"`
	}
	if err := json.Unmarshal(raw, &snapRes); err != nil || !strings.HasPrefix(snapRes.ImageDataURL, "data:image/jpeg;base64,") || snapRes.WinWidth != 1920 {
		t.Fatalf("unexpected snapshot payload: %+v err=%v", snapRes, err)
	}

	// Region validation & round-trip.
	resp, _ = doReq(http.MethodPost, "/api/preview/region", preview.Region{X: 10, Y: 10, Width: 32, Height: 32, WinWidth: 1920, WinHeight: 1080})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for tiny region, got %d", resp.StatusCode)
	}
	resp, raw = doReq(http.MethodPost, "/api/preview/region", preview.Region{X: 200, Y: 120, Width: 1100, Height: 800, WinWidth: 1920, WinHeight: 1080})
	if resp.StatusCode != http.StatusOK || !rs.Configured() {
		t.Fatalf("expected region save success, got %d %s", resp.StatusCode, raw)
	}

	// Upload & Remove actions toggle PreviewEnabled and invoke storage client.
	resp, raw = doReq(http.MethodPost, "/api/preview/upload", nil)
	if resp.StatusCode != http.StatusOK || !ctrl.Snapshot().PreviewEnabled || len(storage.uploaded) != 1 {
		t.Fatalf("unexpected upload state: status=%d raw=%s active=%v uploads=%d", resp.StatusCode, raw, ctrl.Snapshot().PreviewEnabled, len(storage.uploaded))
	}
	resp, _ = doReq(http.MethodPost, "/api/preview/remove", nil)
	if resp.StatusCode != http.StatusOK || ctrl.Snapshot().PreviewEnabled || len(storage.deleted) != 1 {
		t.Fatalf("unexpected remove state: status=%d active=%v deletes=%d", resp.StatusCode, ctrl.Snapshot().PreviewEnabled, len(storage.deleted))
	}

	// Forget region and config.
	resp, _ = doReq(http.MethodDelete, "/api/preview/region", nil)
	if resp.StatusCode != http.StatusOK || rs.Configured() {
		t.Fatalf("expected region cleared, got %d", resp.StatusCode)
	}
	resp, _ = doReq(http.MethodDelete, "/api/preview/config", nil)
	if resp.StatusCode != http.StatusOK || ps.Configured() || ctrl.Snapshot().PreviewConfigured {
		t.Fatalf("expected config cleared, got %d", resp.StatusCode)
	}
}
