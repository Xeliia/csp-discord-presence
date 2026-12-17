# CSP Presence

A lightweight, native Windows companion for **Clip Studio Paint** written in Go. It publishes context-aware **Discord Rich Presence** (`Workspace`, `Drawing`, `Background`, `Idle`) and tracks cumulative active drawing time per artwork locally in SQLite.

> **Status** — The Phase 0 Windows probe is runnable. The companion itself is still a scaffold. See the [live findings](.docs/phase-0-feasibility.md).

## Documentation

Planning, architecture, and development continuity docs live in [`.docs/`](.docs/README.md):

- [`.docs/README.md`](.docs/README.md) — Quick-resume guide & current status
- [`.docs/final-project-plan.md`](.docs/final-project-plan.md) — Full project plan, roadmap, and v1.0 Definition of Done
- [`.docs/architecture.md`](.docs/architecture.md) — Architecture diagrams, state machine, module layout, and SQLite schema
- [`.docs/phase-0-feasibility.md`](.docs/phase-0-feasibility.md) — Phase 0 Windows/CSP/Discord verification checklist

## Quick Start

Requires **Go 1.26+** on Windows 10/11.

```powershell
# Run unit tests
go test ./...

# Check Paint, idle time and Discord pipe availability without setting an activity
go run ./cmd/csp-probe -once -discord-app-id=

# Optional visible Discord test. Use your Developer Portal application ID.
go run ./cmd/csp-probe -discord-app-id "<APPLICATION_ID>" -duration 16s
```

The probe prints local window titles, which can contain private names. The Discord test sends only fixed text and clears it on normal exit. Configuration file support is planned.
