package preview

import (
	"bytes"
	"context"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newTestClient(srv *httptest.Server, secretKey, bucket string) *Client {
	return &Client{
		baseURL:    srv.URL,
		secretKey:  secretKey,
		bucket:     bucket,
		httpClient: srv.Client(),
	}
}

func TestConfigValidate(t *testing.T) {
	valid := Config{
		URL:       "https://example.supabase.co/",
		SecretKey: "sb_secret_test_123",
	}
	if err := valid.Validate(); err != nil {
		t.Fatalf("expected valid config, got %v", err)
	}
	if valid.URL != "https://example.supabase.co" {
		t.Fatalf("expected trailing slash trimmed, got %q", valid.URL)
	}
	if valid.Bucket != DefaultBucket {
		t.Fatalf("expected default bucket %q, got %q", DefaultBucket, valid.Bucket)
	}

	badCases := []struct {
		name string
		cfg  Config
	}{
		{"missing url", Config{SecretKey: "sb_secret_1"}},
		{"http url rejected", Config{URL: "http://example.supabase.co", SecretKey: "sb_secret_1"}},
		{"url with query rejected", Config{URL: "https://example.supabase.co?x=1", SecretKey: "sb_secret_1"}},
		{"missing key", Config{URL: "https://example.supabase.co"}},
		{"key with space", Config{URL: "https://example.supabase.co", SecretKey: "sb secret"}},
		{"bad bucket", Config{URL: "https://example.supabase.co", SecretKey: "sb_secret_1", Bucket: "Bad_Bucket"}},
	}
	for _, tc := range badCases {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.cfg.Validate(); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
}

func TestClientLifecycle(t *testing.T) {
	const testKey = "sb_secret_unit_test_only"
	var uploadedName string
	var uploadedBytes []byte

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("apikey") != testKey || r.Header.Get("Authorization") != "Bearer "+testKey {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"unauthorized","message":"missing key"}`))
			return
		}

		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/storage/v1/bucket/csp-previews":
			_, _ = w.Write([]byte(`{"id":"csp-previews","name":"csp-previews","public":true,"file_size_limit":262144}`))

		case r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/storage/v1/object/csp-previews/"):
			if r.Header.Get("Content-Type") != "image/png" {
				t.Fatalf("unexpected Content-Type: %q", r.Header.Get("Content-Type"))
			}
			if r.Header.Get("x-upsert") != "false" {
				t.Fatalf("unexpected x-upsert: %q", r.Header.Get("x-upsert"))
			}
			uploadedName = strings.TrimPrefix(r.URL.Path, "/storage/v1/object/csp-previews/")
			uploadedBytes, _ = io.ReadAll(r.Body)
			_, _ = w.Write([]byte(`{"Key":"csp-previews/` + uploadedName + `"}`))

		case r.Method == http.MethodDelete && r.URL.Path == "/storage/v1/object/csp-previews/"+uploadedName:
			if uploadedBytes == nil {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			uploadedBytes = nil
			_, _ = w.Write([]byte(`{"message":"Successfully deleted"}`))

		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := newTestClient(srv, testKey, DefaultBucket)
	ctx := context.Background()

	info, err := client.CheckBucket(ctx)
	if err != nil {
		t.Fatalf("CheckBucket failed: %v", err)
	}
	if !info.Public || info.FileSizeLimit != MaxImageBytes {
		t.Fatalf("unexpected bucket info: %+v", info)
	}

	pngBytes, err := SyntheticPNG()
	if err != nil {
		t.Fatalf("SyntheticPNG failed: %v", err)
	}
	obj, err := client.UploadPNG(ctx, pngBytes)
	if err != nil {
		t.Fatalf("UploadPNG failed: %v", err)
	}
	if !strings.HasSuffix(obj, ".png") || len(obj) != 36 {
		t.Fatalf("unexpected object name %q (len=%d)", obj, len(obj))
	}
	if !bytes.Equal(uploadedBytes, pngBytes) {
		t.Fatal("uploaded bytes mismatch")
	}

	publicURL, err := client.PublicURL(obj)
	if err != nil {
		t.Fatalf("PublicURL failed: %v", err)
	}
	wantURL := srv.URL + "/storage/v1/object/public/csp-previews/" + obj
	if publicURL != wantURL {
		t.Fatalf("publicURL = %q, want %q", publicURL, wantURL)
	}
	if _, err := client.PublicURL("../bad.png"); err == nil {
		t.Fatal("expected error for invalid object path")
	}

	if err := client.Delete(ctx, obj); err != nil {
		t.Fatalf("Delete failed: %v", err)
	}
	// Second delete returns 404 from server and should still succeed cleanly.
	if err := client.Delete(ctx, obj); err != nil {
		t.Fatalf("idempotent Delete failed: %v", err)
	}
}

func TestUploadPNGValidation(t *testing.T) {
	client := &Client{baseURL: "https://example.supabase.co", secretKey: "k", bucket: DefaultBucket, httpClient: http.DefaultClient}
	ctx := context.Background()

	if _, err := client.UploadPNG(ctx, nil); err == nil {
		t.Fatal("expected error for empty payload")
	}
	if _, err := client.UploadPNG(ctx, []byte("not a png")); err == nil {
		t.Fatal("expected error for non-PNG payload")
	}
	tooBig := make([]byte, MaxImageBytes+1)
	copy(tooBig, pngMagic)
	if _, err := client.UploadPNG(ctx, tooBig); err == nil {
		t.Fatal("expected error for oversized payload")
	}
}

func TestSyntheticPNG(t *testing.T) {
	data, err := SyntheticPNG()
	if err != nil {
		t.Fatalf("SyntheticPNG failed: %v", err)
	}
	if len(data) == 0 || len(data) > MaxImageBytes {
		t.Fatalf("synthetic PNG size = %d bytes, want 1..%d", len(data), MaxImageBytes)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("png.Decode failed: %v", err)
	}
	if img.Bounds().Dx() != 256 || img.Bounds().Dy() != 256 {
		t.Fatalf("unexpected bounds %v", img.Bounds())
	}
}

func TestConfigFromEnv(t *testing.T) {
	dir := t.TempDir()
	envFile := filepath.Join(dir, ".env")
	content := `
# comment
CSP_SUPABASE_URL="https://fromfile.supabase.co/"
CSP_SUPABASE_SECRET_KEY='sb_secret_from_file'
CSP_SUPABASE_BUCKET=csp-previews
`
	if err := os.WriteFile(envFile, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}

	t.Setenv("CSP_SUPABASE_URL", "")
	t.Setenv("CSP_SUPABASE_SECRET_KEY", "sb_secret_from_env")
	t.Setenv("CSP_SUPABASE_BUCKET", "")

	cfg, err := ConfigFromEnv(envFile)
	if err != nil {
		t.Fatalf("ConfigFromEnv failed: %v", err)
	}
	if cfg.URL != "https://fromfile.supabase.co" {
		t.Fatalf("URL = %q", cfg.URL)
	}
	if cfg.SecretKey != "sb_secret_from_env" {
		t.Fatalf("expected process env to override file secret key")
	}
}
