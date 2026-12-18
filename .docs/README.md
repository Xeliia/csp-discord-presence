# Project Continuity & Dev Docs (`.docs`)

Welcome back. Read this file first whenever you clone this repository on a new machine to get back up to speed quickly.

## What We Are Building

A lightweight, native Windows Go companion for **Clip Studio Paint (CSP)** that publishes context-aware **Discord Rich Presence** (`Workspace`, `Drawing`, `Background`, `Idle`) and tracks cumulative active drawing time per artwork in SQLite—without modifying CSP or uploading artwork.

## Document Map

| File | Purpose |
|---|---|
| [engineering-instructions.md](./engineering-instructions.md) | **Read first:** Development rules, Git rules, and phase-by-phase implementation workflow |
| [final-project-plan.md](./final-project-plan.md) | Full product vision, scope, phased roadmap, config spec, and v1.0 Definition of Done |
| [architecture.md](./architecture.md) | System architecture, state machine diagram, module contracts, SQLite schema, and Win32/Discord constraints |
| [phase-0-feasibility.md](./phase-0-feasibility.md) | Live checklist & findings log for Phase 0 (CSP process/window titles, stylus idle behavior, Discord IPC) |
| [phase-1-presence.md](./phase-1-presence.md) | Process watcher, Discord IPC, verification results and remaining manual checks |
| [phase-2-documents.md](./phase-2-documents.md) | Floating captions, optional local title OCR, manual aliases and verification |
| [phase-3-activity.md](./phase-3-activity.md) | Focus, idle detection, local preview, session timestamps and verification |
| [phase-4-tracking.md](./phase-4-tracking.md) | SQLite history, project identity, active time, recovery and privacy options |
| [phase-5-release.md](./phase-5-release.md) | TOML configuration, Windows startup, package builds, performance and release checks |
| [known-issues.md](./known-issues.md) | Current limitations, practical workarounds, proposed fixes, shared Discord ID and memory measurements |
| [quality-of-life.md](./quality-of-life.md) | OCR safeguards, local project IDs, private history, session edits and retry verification |
| [phase-6a-tray.md](./phase-6a-tray.md) | Windows notification icon, privacy, pause, local daily stats, memory checks and exit |
| [canvas-preview.md](./canvas-preview.md) | Opt-in BYO Supabase Canvas Preview architecture, decisions, and live verification |
| [ci-cd-plan.md](./ci-cd-plan.md) | Future GitHub Actions CI & tag-based release workflow plan (not yet implemented) |

> **Note:** Earlier brainstorming drafts are stored locally in `.old-idea/` (gitignored).

## Current Status

- **v0.5** — [Paint Work time](./phase-6a-tray.md#v05-paint-work-time) adds explicit row selection and a separate Discord and tray reading from Paint's English Information palette. Local session history remains independent.

- **Phase 0** — [Live findings and remaining checks](./phase-0-feasibility.md) recorded on Windows with Paint 4.0.3 and Discord desktop.
- Paint process identity and Discord publish/clear worked. The Gaomon/Wintab sample showed idle resets. The generic window caption persisted with a canvas open. Document detection and pen reliability require more evidence.
- **Phase 1 implemented** — [Minimal presence](./phase-1-presence.md) runs as a single-instance console watcher. A live timed test confirmed publish and clear. Automatic recovery was tested with simulated disconnects.
- **Phase 2 implemented** — [Document detection](./phase-2-documents.md) uses native floating canvas captions and optional local title-bar OCR for docked tabs. The watcher also supports a public alias. Detected names are opt-in.
- **Phase 3 implemented** — [Activity states](./phase-3-activity.md) now drive Discord presence. A local preview verified workspace, drawing, background, idle and return transitions. Unconfirmed samples use the generic fallback.
- **Phase 4 implemented** — [Local project tracking](./phase-4-tracking.md) persists drawing time across launches. Sharing cumulative time on Discord is opt-in. Preview skips history entirely.
- **Phase 5 release candidate** — [Configuration and lifecycle](./phase-5-release.md) are implemented with a portable Windows build. Finish the remaining live checks before marking v1.0 stable.
- **Pre-Phase 6 follow-up** — Configured packages now include the publisher's Discord ID and a multi-size Windows executable icon. The watcher defers SQLite work and reduces process-scan allocations. See [known issues](./known-issues.md) before planning further work.
- **Reliability and privacy** — [Automated checks](./quality-of-life.md) cover confirmed OCR changes, background expiry, SQLite retries, private history and previewed session moves and deletions.
- **Phase 6A preview** — [Tray controls](./phase-6a-tray.md) are the default in v0.1.1. Use `-tray=false` for console diagnostics. Other Phase 6 work is still pending.
- **Source follow-up** — [Clip Studio Start and edited titles](./phase-6a-tray.md#clip-studio-start-and-edited-titles) adds a main menu card, consistent background and idle labels, and a fix for docked names dropped after edits.
- **Canvas Preview (BYO Supabase)** — [Design & live verification](./canvas-preview.md) adds manual on-demand canvas snapshot uploads (`Upload / Update / Remove Canvas Preview`), 2-corner docked `Canvas Area` calibration (`Ctrl+Shift+F9`), bottom-right CSP logo badge (`small_image`), and 30-minute background docked canvas retention.

## Quick Commands (Windows / PowerShell)

```powershell
# Run tests
go test ./...

# Run the watcher after setting CSP_DISCORD_APP_ID
go run ./cmd/csp-presence

# Check transitions locally without a Discord connection
go run ./cmd/csp-presence -preview -title-ocr -idle-threshold 8s -duration 90s

# Inspect one snapshot without publishing to Discord
go run ./cmd/csp-probe -once -discord-app-id=
```
