# Canvas Preview (BYO Supabase) — Design & Verification Log

Implemented on 2026-12-18 (extending the tray experience beyond the original `v0.5` plan). Users who do not opt into Canvas Preview require no Supabase account or network storage calls.

---

## 1. Key Engineering Decisions

1. **Non-listable public bucket + 128-bit random filenames (Discord `code 4000` fix):**
   - Live testing against Discord IPC (`cmd/csp-probe -test-preview`) showed Discord rejects 400-character Supabase signed URLs (`code 4000`) because `assets.large_image` enforces a shorter length cap.
   - Switching `csp-previews` to `public = true` with **zero `storage.objects` policies** and 16-byte (`32`-hex) random filenames (`<32hex>.png`) produces ~115-character public GET URLs while keeping anonymous listing, uploads, overwrites, and deletes blocked.
   - `scripts/supabase-preview.sql` verifies Storage is empty with zero object policies before creating `csp-previews` (`file_size_limit = 262144`, `allowed_mime_types = ['image/png']`).

2. **Per-user local credential storage (Windows Defender DPAPI finding):**
   - Linking `crypt32.dll` (`CryptProtectData`/`CryptUnprotectData`) alongside `net/http` triggered a Windows Defender real-time heuristic quarantine on the unsigned `preview.test.exe` binary.
   - Credentials are stored in `%LOCALAPPDATA%\CSPPresence\preview-supabase.json` (`0600` inside `0700` dir, matching `history.key` and `work-time.json`) using a dedicated empty Supabase project (`sb_secret_...`). Secret keys and preview URLs are never written to logs.

3. **Manual on-demand tray upload (zero background requests):**
   - Instead of capturing automatically on every canvas poll/entry, the artist clicks **Upload Canvas Preview** (or **Update Canvas Preview**) in the tray.
   - Replacing an active preview automatically deletes the previous object so at most one PNG remains in `csp-previews`.
   - Active previews are deleted immediately on **Remove Canvas Preview**, **Hide Discord activity**, **Pause watcher**, Paint exit, **Forget Supabase Preview…**, or **Exit CSP Presence**, with `%LOCALAPPDATA%\CSPPresence\preview-pending.json` enabling startup crash recovery (`CleanupPending`).

4. **Canvas-only GDI capture & non-focus-stealing confirmation:**
   - Floating canvas windows (`paintCanvasClass`) capture their client rect automatically.
   - Docked canvases use a user-calibrated 2-corner `Ctrl+Shift+F9` rectangle (`%LOCALAPPDATA%\CSPPresence\preview-region.json`) verified against Paint's window dimensions (`±4 px`) and `WindowFromPoint` + `GetAncestor` occlusion checks, downsampled in memory to `<= 512 px` / `<= 256 KiB` PNG.
   - Upload success notifies via a Windows tray balloon (`showBalloon`) rather than a modal `MessageBox` so Paint retains foreground focus for title/Work-time OCR.

5. **Bottom-right CSP logo badge & 30-minute docked background retention:**
   - While Canvas Preview is active (`want.Image = previewURL`), `Runner` sets `want.SmallImage = Presenter.Logo` and `want.SmallText = "Clip Studio Paint"` when `csp_logo_asset_key` (or build-time `defaultLogo`) is configured.
   - Confirmed docked OCR canvases (`r.last.Source == "ocr"`) stay valid for **30 minutes** when Paint moves to the background (`FocusOther`) so alt-tabbing does not prematurely drop Discord back to `In Clip Studio Paint`.

---

## 2. Verification Evidence

- **Automated tests & vet (`go vet ./...`, `go test ./...`, `go build ./...`):**
  - `internal/preview`: HTTP `httptest` bucket/upload/delete lifecycle, PNG validation, `EncodeThumbnailPNG` aspect-ratio & `<= 256 KiB` step-down, `Region` validation/store, `.env` parsing, and `Manager` on-demand upload/replace/clear + crash-pending tests.
  - `internal/discord`: `TestPublishSmallImageAssets` verifying `assets.large_image`, `assets.small_image`, and `assets.small_text` IPC serialization.
  - `internal/app`: `TestPreviewControls` and `TestRunnerCanvasPreviewLifecycle` covering active URL preservation across background/idle/unconfirmed polls, bottom-right `SmallImage` toggle/revert, and cleanup on Paint exit.
  - `internal/document`: `TestDockedAgreementAndExpiry` verifying 30-minute background docked retention and 30-second pending expiry.
  - `internal/tray`: `TestWindowsMenu` verifying tray items across unconfigured, configured, active preview, and calibrated region states.
- **Live desktop & Supabase verification (Windows 11 x64 + CSP PRO 4.0.3 + Discord Desktop):**
  - Synthetic 256×256 PNG uploaded to `csp-previews`, rendered cleanly in Discord Rich Presence, and verified deleted on cleanup.
  - Real cropped artwork preview verified rendering on Discord alongside `Drawing: idk-ahhhh(30-11-26)`, `3500 × 4500 px · Work time: 28h 18m`, and live session timer.
  - Supabase `edge_logs` confirmed CSP Presence issued only explicit requests during tests/uploads (16 `Go-http-client/2.0` requests total vs 175 Supabase Dashboard UI/health polling calls).
