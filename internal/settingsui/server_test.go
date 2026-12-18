package settingsui

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Xeliia/csp-discord-presence/internal/app"
	"github.com/Xeliia/csp-discord-presence/internal/config"
	"github.com/Xeliia/csp-discord-presence/internal/preview"
)

func startTestServer(t *testing.T) (*Server, string, *app.Controls) {
	t.Helper()
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.toml")
	ctrl := app.NewControls(true, false)
	ps := preview.OpenStore(dir)
	rs := preview.OpenRegionStore(dir)

	srv := New(Deps{
		ConfigPath:   cfgPath,
		Version:      "v0.5-test",
		Controls:     ctrl,
		PreviewStore: ps,
		RegionStore:  rs,
		LogoPNG:      []byte{0x89, 'P', 'N', 'G'},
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
