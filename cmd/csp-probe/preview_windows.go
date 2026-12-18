//go:build windows

package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/Xeliia/csp-discord-presence/internal/discord"
	"github.com/Xeliia/csp-discord-presence/internal/preview"
)

func runPreviewProbe(ctx context.Context, envPath, appID string, hold time.Duration) error {
	fmt.Println("=== CSP Presence — Canvas Preview Synthetic Probe ===")

	cfg, err := preview.ConfigFromEnv(envPath)
	if err != nil {
		return fmt.Errorf("load Supabase config (%s): %w", envPath, err)
	}
	client, err := preview.NewClient(cfg)
	if err != nil {
		return err
	}

	info, err := client.CheckBucket(ctx)
	if err != nil {
		return err
	}
	fmt.Printf("[Supabase] bucket=%q public=%v file_size_limit=%d bytes\n", info.ID, info.Public, info.FileSizeLimit)
	if !info.Public {
		return fmt.Errorf("bucket %q has public=false; run scripts/supabase-preview.sql (or set public=true) so Discord can load short URLs", info.ID)
	}

	pngBytes, err := preview.SyntheticPNG()
	if err != nil {
		return fmt.Errorf("generate synthetic PNG: %w", err)
	}
	obj, err := client.UploadPNG(ctx, pngBytes)
	if err != nil {
		return err
	}
	fmt.Printf("[Supabase] uploaded object=%q size=%d bytes\n", obj, len(pngBytes))

	publicURL, err := client.PublicURL(obj)
	if err != nil {
		_ = client.Delete(context.Background(), obj)
		return err
	}

	defer func() {
		delCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := client.Delete(delCtx, obj); err != nil {
			fmt.Printf("[Supabase] cleanup delete FAILED for %q: %v\n", obj, err)
			return
		}
		fmt.Printf("[Supabase] deleted object=%q\n", obj)
		if status, err := fetchStatus(delCtx, publicURL); err == nil {
			fmt.Printf("[Supabase] post-delete public URL check: HTTP %d\n", status)
		}
	}()

	fmt.Printf("[Supabase] public URL ready (length=%d chars; redacted from output)\n", len(publicURL))

	if err := verifyPNGFetch(ctx, publicURL, len(pngBytes)); err != nil {
		return fmt.Errorf("public URL download verification failed: %w", err)
	}
	fmt.Printf("[Supabase] public URL GET verified (%d bytes, image/png)\n", len(pngBytes))

	if strings.TrimSpace(appID) == "" {
		fmt.Println("[Discord] skipped SET_ACTIVITY (pass -discord-app-id or set CSP_DISCORD_APP_ID to test image rendering)")
		return nil
	}

	pipe, err := discord.OpenPipe()
	if err != nil {
		return fmt.Errorf("open Discord IPC: %w", err)
	}
	dc, err := discord.Publish(pipe, appID, discord.Activity{
		Details: "Canvas Preview Probe",
		State:   "Synthetic PNG test",
		Image:   publicURL,
	})
	if err != nil {
		return fmt.Errorf("Discord SET_ACTIVITY with public URL (len=%d) failed: %w", len(publicURL), err)
	}
	fmt.Printf("[Discord] SET_ACTIVITY acknowledged with public URL (len=%d) — check your profile now for %s\n", len(publicURL), hold)

	timer := time.NewTimer(hold)
	defer timer.Stop()
	select {
	case <-ctx.Done():
	case <-timer.C:
	}

	if err := dc.Close(); err != nil {
		fmt.Printf("[Discord] clear failed: %v\n", err)
	} else {
		fmt.Println("[Discord] clear acknowledged")
	}
	return nil
}

func verifyPNGFetch(ctx context.Context, rawURL string, wantBytes int) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	httpClient := &http.Client{Timeout: 15 * time.Second}
	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	ct := resp.Header.Get("Content-Type")
	if !strings.Contains(strings.ToLower(ct), "image/png") {
		return fmt.Errorf("unexpected Content-Type %q", ct)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, preview.MaxImageBytes+1))
	if err != nil {
		return err
	}
	if len(body) != wantBytes {
		return fmt.Errorf("downloaded %d bytes, expected %d", len(body), wantBytes)
	}
	return nil
}

func fetchStatus(ctx context.Context, rawURL string) (int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return 0, err
	}
	httpClient := &http.Client{Timeout: 10 * time.Second}
	resp, err := httpClient.Do(req)
	if err != nil {
		return 0, err
	}
	resp.Body.Close()
	return resp.StatusCode, nil
}
