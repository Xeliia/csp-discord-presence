# CI/CD & Tag-Based Release Plan

> [!NOTE]
> **Status:** Planned / Future Research (not implemented). Documented for future setup after researching runner behavior, signing, and workflow security.

## Goal

Automate build/test checks on code changes without creating noisy releases on every commit—keeping GitHub Releases strictly tied to intentional version tags (`v*`).

---

## Proposed 2-Workflow Architecture (GitHub Actions)

### 1. Continuous Integration (`.github/workflows/ci.yml`)

- **Triggers:** `push` and `pull_request` on `main` (scoped to `**.go`, `go.mod`, `go.sum`, `assets/**`, `scripts/**`, and workflow files via `paths`, so pure documentation edits skip runner minutes).
- **Runner:** `windows-latest`
- **Permissions:** `contents: read`
- **Checks:**
  1. Check out repository and set up the Go toolchain version declared in `go.mod` (`1.26`).
  2. `go mod verify`
  3. `go vet ./...`
  4. `go test -count=1 ./...`
  5. `go build ./...`
- **Behavior:** Verifies compilation and tests only; **never** creates tags or GitHub Releases.

### 2. Tag-Triggered Release (`.github/workflows/release.yml`)

- **Triggers:**
  - `push.tags`: `['v*']` (normal commits to `main` never trigger this workflow)
  - Optional `workflow_dispatch` for dry-run packaging tests without publishing
- **Runner:** `windows-latest`
- **Permissions:** `contents: write`
- **Configuration (GitHub Repository Variables, non-secret):**
  - `CSP_RELEASE_APP_ID`: public Discord Application ID (`1583104723421233154`)
  - `CSP_RELEASE_LOGO_ASSET`: Discord Rich Presence asset key (`csp_logo`)
- **Steps:**
  1. Check out repository (clean workspace, guaranteeing local `.env`, `notes.txt`, and user databases cannot slip into the archive).
  2. Set up Go from `go.mod`.
  3. Run tests (`go test -count=1 ./...`) and `go vet ./...`.
  4. Run `.\scripts\build-release.ps1` (reads `CSP_RELEASE_APP_ID` and `CSP_RELEASE_LOGO_ASSET` from `env`).
  5. Create a GitHub Release on the pushed tag using the built-in `GITHUB_TOKEN`, attaching `dist/csp-presence-windows-amd64.zip` and `dist/csp-presence-windows-amd64.zip.sha256`.

---

## Research Questions Before Implementing

1. **Headless `windows-latest` test compatibility:**
   - Verify whether `TestWindowsMenu` in `internal/tray`, `TestWindowsIcon` in `cmd/csp-presence`, and `BenchmarkSyntheticOCR` WinRT calls behave cleanly under non-interactive GitHub Actions Windows runners (note `measure-idle.ps1 -Tray` requires an active notification area, which headless runners lack).
2. **Runner quota & billing:**
   - While private, GitHub Free includes 2,000 minutes/month and `windows-latest` counts at a **2× multiplier**. Once public, standard hosted runners are unlimited.
3. **Draft vs. auto-publish:**
   - Decide whether `release.yml` should set `draft: true` (attaches built ZIP + checksum into a draft for manual review/note editing before publishing) or publish immediately from `CHANGELOG` / tag annotation notes.
4. **Windows code signing & SmartScreen:**
   - Future v1.0 releases may need Authenticode signing (or a documented open-source signing program) in the release job before wide distribution so Windows SmartScreen warnings are minimized.
5. **Workflow supply-chain hardening:**
   - Pin third-party GitHub Actions (`actions/checkout`, `actions/setup-go`, release uploader) to full commit SHAs rather than floating version tags, keep `permissions` minimal, and never pass secrets into forked PR contexts.
