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

> **Note:** Earlier brainstorming drafts are stored locally in `.old-idea/` (gitignored).

## Current Status

- **Active Phase:** Phase 0 — Feasibility Spike (not yet started)
- **Completed:**
  - Synthesized final project plan and architecture.
  - Initialized Go module (`github.com/Xeliia/csp-discord-presence`, Go 1.24+).
  - Scaffolded `cmd/csp-presence/main.go`, canonical 5-state evaluator (`internal/monitor/state.go` + unit tests), and `config.example.toml`.
- **Next Immediate Action:**
  1. Run a small Windows probe against a live Clip Studio Paint instance and fill in [phase-0-feasibility.md](./phase-0-feasibility.md).
  2. Confirm exact window title formats, `CLIPStudioPaint.exe` vs `CLIPStudio.exe`, tablet input interaction with `GetLastInputInfo`, and Discord IPC connectivity.
  3. Move into Phase 1 (minimal CSP process detection + Discord RPC presence).

## Quick Commands (Windows / PowerShell)

```powershell
# Run tests
go test ./...

# Build the Windows executable
go build -o bin/csp-presence.exe ./cmd/csp-presence

# Run directly
go run ./cmd/csp-presence
```
