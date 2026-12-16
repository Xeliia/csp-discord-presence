# CSP Presence

A lightweight, native Windows companion for **Clip Studio Paint** written in Go. It publishes context-aware **Discord Rich Presence** (`Workspace`, `Drawing`, `Background`, `Idle`) and tracks cumulative active drawing time per artwork locally in SQLite.

> **Status:** Initialized scaffold — ready for Phase 0 feasibility testing.

## Documentation

Planning, architecture, and development continuity docs live in [`.docs/`](.docs/README.md):

- [`.docs/README.md`](.docs/README.md) — Quick-resume guide & current status
- [`.docs/final-project-plan.md`](.docs/final-project-plan.md) — Full project plan, roadmap, and v1.0 Definition of Done
- [`.docs/architecture.md`](.docs/architecture.md) — Architecture diagrams, state machine, module layout, and SQLite schema
- [`.docs/phase-0-feasibility.md`](.docs/phase-0-feasibility.md) — Phase 0 Windows/CSP/Discord verification checklist

## Quick Start

Requires **Go 1.24+** on Windows 10/11.

```powershell
# Run unit tests
go test ./...

# Build executable
go build -o bin/csp-presence.exe ./cmd/csp-presence
```

Copy `config.example.toml` to `config.toml` when configuration support is implemented (ignored by git).
