// Package preview implements private BYO Supabase Storage operations and
// synthetic test image generation for opt-in Canvas Preview thumbnails.
package preview

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const (
	DefaultBucket = "csp-previews"
	MaxImageBytes = 256 * 1024 // 256 KiB, matching scripts/supabase-preview.sql
)

var (
	pngMagic    = []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}
	bucketRegex = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`)
)

// Config holds the user's dedicated Supabase Storage project connection settings.
type Config struct {
	URL       string
	SecretKey string
	Bucket    string
}

// Validate normalizes and checks Config fields. SecretKey is never echoed in errors.
func (c *Config) Validate() error {
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	c.SecretKey = strings.TrimSpace(c.SecretKey)
	c.Bucket = strings.TrimSpace(c.Bucket)
	if c.Bucket == "" {
		c.Bucket = DefaultBucket
	}

	if c.URL == "" {
		return errors.New("supabase project URL is required")
	}
	u, err := url.Parse(c.URL)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.RawQuery != "" || u.Fragment != "" {
		return errors.New("supabase project URL must be a valid https:// base URL")
	}
	if c.SecretKey == "" {
		return errors.New("supabase secret key is required")
	}
	if strings.ContainsAny(c.SecretKey, " \t\r\n") {
		return errors.New("supabase secret key cannot contain whitespace")
	}
	if !bucketRegex.MatchString(c.Bucket) {
		return errors.New("supabase bucket name must match ^[a-z0-9][a-z0-9_-]{0,62}$")
	}
	return nil
}

// BucketInfo reports metadata returned by Supabase Storage for a bucket.
type BucketInfo struct {
	ID               string   `json:"id"`
	Name             string   `json:"name"`
	Public           bool     `json:"public"`
	FileSizeLimit    int64    `json:"file_size_limit"`
	AllowedMimeTypes []string `json:"allowed_mime_types"`
}

// Client talks to the Supabase Storage REST API over HTTPS.
type Client struct {
	baseURL    string
	secretKey  string
	bucket     string
	httpClient *http.Client
}

// NewClient validates cfg and returns a configured Storage client.
func NewClient(cfg Config) (*Client, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return &Client{
		baseURL:    cfg.URL,
		secretKey:  cfg.SecretKey,
		bucket:     cfg.Bucket,
		httpClient: &http.Client{Timeout: 15 * time.Second},
	}, nil
}

func (c *Client) setAuth(req *http.Request) {
	req.Header.Set("apikey", c.secretKey)
	req.Header.Set("Authorization", "Bearer "+c.secretKey)
}

// CheckBucket verifies connectivity and inspects the target bucket configuration.
func (c *Client) CheckBucket(ctx context.Context) (BucketInfo, error) {
	endpoint := fmt.Sprintf("%s/storage/v1/bucket/%s", c.baseURL, url.PathEscape(c.bucket))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return BucketInfo{}, err
	}
	c.setAuth(req)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return BucketInfo{}, fmt.Errorf("check bucket request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return BucketInfo{}, readStorageError("check bucket", resp)
	}
	var info BucketInfo
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64*1024)).Decode(&info); err != nil {
		return BucketInfo{}, fmt.Errorf("decode bucket response: %w", err)
	}
	return info, nil
}

// UploadPNG uploads a compressed PNG thumbnail under a random object name and returns the object path.
func (c *Client) UploadPNG(ctx context.Context, pngData []byte) (string, error) {
	if len(pngData) == 0 {
		return "", errors.New("thumbnail payload is empty")
	}
	if len(pngData) > MaxImageBytes {
		return "", fmt.Errorf("thumbnail payload (%d bytes) exceeds %d byte limit", len(pngData), MaxImageBytes)
	}
	if !bytes.HasPrefix(pngData, pngMagic) {
		return "", errors.New("thumbnail payload is not a valid PNG")
	}

	var rnd [16]byte
	if _, err := rand.Read(rnd[:]); err != nil {
		return "", fmt.Errorf("generate random object name: %w", err)
	}
	objectPath := hex.EncodeToString(rnd[:]) + ".png"

	endpoint := fmt.Sprintf("%s/storage/v1/object/%s/%s", c.baseURL, url.PathEscape(c.bucket), objectPath)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(pngData))
	if err != nil {
		return "", err
	}
	c.setAuth(req)
	req.Header.Set("Content-Type", "image/png")
	req.Header.Set("x-upsert", "false")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("upload PNG request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		return "", readStorageError("upload PNG", resp)
	}
	return objectPath, nil
}

// PublicURL returns the direct HTTPS URL for objectPath inside the non-listable
// public bucket. Callers must never log the returned URL.
func (c *Client) PublicURL(objectPath string) (string, error) {
	escapedPath, err := escapeObjectPath(objectPath)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s/storage/v1/object/public/%s/%s", c.baseURL, url.PathEscape(c.bucket), escapedPath), nil
}

// Delete removes objectPath from the bucket. A missing object (404) is treated as already deleted.
func (c *Client) Delete(ctx context.Context, objectPath string) error {
	escapedPath, err := escapeObjectPath(objectPath)
	if err != nil {
		return err
	}

	endpoint := fmt.Sprintf("%s/storage/v1/object/%s/%s", c.baseURL, url.PathEscape(c.bucket), escapedPath)
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, endpoint, nil)
	if err != nil {
		return err
	}
	c.setAuth(req)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("delete object request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusNoContent || resp.StatusCode == http.StatusNotFound {
		return nil
	}
	return readStorageError("delete object", resp)
}

func escapeObjectPath(objectPath string) (string, error) {
	trimmed := strings.TrimSpace(objectPath)
	if trimmed == "" || strings.HasPrefix(trimmed, "/") || strings.Contains(trimmed, "..") {
		return "", errors.New("invalid object path")
	}
	parts := strings.Split(trimmed, "/")
	for i, part := range parts {
		if part == "" {
			return "", errors.New("invalid object path")
		}
		parts[i] = url.PathEscape(part)
	}
	return strings.Join(parts, "/"), nil
}

func readStorageError(op string, resp *http.Response) error {
	var body struct {
		Error      string `json:"error"`
		Message    string `json:"message"`
		StatusCode any    `json:"statusCode"`
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	_ = json.Unmarshal(raw, &body)
	detail := body.Message
	if detail == "" {
		detail = body.Error
	}
	if detail != "" {
		return fmt.Errorf("%s failed (HTTP %d): %s", op, resp.StatusCode, detail)
	}
	return fmt.Errorf("%s failed (HTTP %d)", op, resp.StatusCode)
}
