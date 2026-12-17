# Phase 5 — Windows release candidate

Built and checked on Windows x64 on 2026-12-17. The [README](../README.md) covers installation, settings, the Discord Developer Portal, troubleshooting and removal. Phase 5 shipped a console watcher. The [Phase 6A preview](phase-6a-tray.md) adds optional tray controls. The installer is future work.

## Settings and lifecycle

- The watcher reads `%APPDATA%\CSPPresence\config.toml` once at launch. A missing default file uses built-in defaults. An explicit `-config` path must exist. The [example](../config.example.toml) matches the tested defaults. Unknown keys and invalid values fail startup. Use `-check-config` before launching.
- Explicit flags override TOML. The application ID order is CLI, environment, TOML, then a build-time fallback. The default release build now includes a public application ID supplied by the publisher. The repository and example keep it blank. The watcher never reads notes.txt.
- `-preview` bypasses both history and Discord. `-discord=false` leaves tracking active unless separately disabled. Local history lives under `%LOCALAPPDATA%\CSPPresence`. See [Phase 4](phase-4-tracking.md) for the schema and recovery tests.
- Drawing is the only state counted by default. Optional idle and background accounting requires a known project. Every state change ends the preceding time interval. Background identity can be stale for docked tabs. The timer on Discord still runs only during Drawing. The gap limit is three times the configured active polling interval.
- Optional image keys select static assets. The workspace key falls back to the logo. Names, cumulative totals and title OCR stay opt-in. Dimensions can be hidden independently.
- The resident watcher waits across Paint launches. `-exit-on-close` waits until a successful process snapshot identifies Paint, then exits after a successful snapshot confirms closure. Failed reads cannot arm or terminate that mode.
- Windows registration is deliberately a separate action. Set `general.start_with_windows`, then run `-startup apply` from the installed executable. Only that command and `-startup remove` can modify the current user's Run entry. The registration stores quoted absolute paths for the executable and config. Remove the entry before moving the executable. Status and removal work even with a missing or broken file.

## Package

Run these commands in PowerShell from the repository root with Go 1.26 installed.

```powershell
go mod verify
go test -count=1 ./...
go vet ./...
.\scripts\build-release.ps1 -ApplicationId "<PUBLIC_APPLICATION_ID>"
.\dist\csp-presence.exe -config config.example.toml -discord=false -check-config
.\dist\csp-presence.exe -config config.example.toml -preview -duration 10s
```

The build script creates an unsigned, CGO-disabled Windows amd64 executable and `dist\csp-presence-windows-amd64.zip`. It includes the executable, README, example TOML and two reference assets. The release archive is a local artifact, separate from the source commits.

### Pre-Phase 6 changes

The [reliability and privacy follow-up](quality-of-life.md) adds a SHA-256 sidecar alongside the ZIP, private session history, project assignment and automatic storage retries. Its verification log supplements the original matrix below.

- Supply the public numeric ID via `-ApplicationId` or `CSP_RELEASE_APP_ID`. The script checks the packaged fallback with the runtime environment override cleared. To reproduce the original blank-ID package, pass `-Unconfigured`. Existing config overrides still work. Never include secrets.
- The checked-in `cmd/csp-presence/rsrc_windows_amd64.syso` contains 16, 32, 48, 64 and 256 pixel icons compiled from `assets/csp_logo.png`. Run `go generate ./cmd/csp-presence` after replacing the logo. The pinned go-winres tool runs only during regeneration. The shell extracted a 32 pixel icon from the packaged executable and regeneration produced identical bytes.
- Validation passed with an empty profile and no environment ID. The unconfigured package rejected the missing ID as expected. The configured package passed `-check-config` and preview. Neither test posted to Discord. Both versions passed archive checks during development. A live test on a different Discord account remains open.
- SQLite initialization now waits for the first tracked canvas unless a leftover WAL triggers recovery. The connection closes when Paint closes. Startup recovery after an abrupt test process exit, reopening across Paint launches, process-name matching, all Go tests and vet passed.

## Verification matrix

Module verification, the full Go test suite, vet and both local builds passed. The portable archive contained exactly the five expected files. Its executable matched the standalone binary by SHA-256. The original unconfigured package required an ID for Discord mode and accepted offline validation and preview.

| Scenario | Evidence | Remaining check |
|---|---|---|
| Configuration | Tests covered defaults, missing files, unknown options, bad types, invalid intervals, privacy defaults, explicit false overrides and ID precedence. | Try a fresh user profile. |
| Windows sign-in | A fake registry key tested quoting, idempotence, status, removal, overlong commands and protection of foreign entries. | Test a real login and removal on a disposable profile. No login settings changed during verification. |
| Process lifecycle | The packaged watcher detected two launches and closures of a five-second Windows test process. One-session mode waited through initial absence and exited after closure. The second watcher exited immediately. | Repeat with real Paint and a saved test canvas, including Paint already running. |
| Workspace and documents | Earlier live readings covered docked OCR, floating captions and empty workspace. Tests cover rapid switches, cooldown, missing data, default names and per-project attribution. | Check Save As, rename and reopen across days with real documents. |
| Background, idle and return | Phase 3 verified live transitions with a shortened threshold. Tests cover configurable intervals, offline accounting, non-drawing opt-ins and timer resets. | Repeat the five-minute boundary with pen input. |
| Sleep and recovery | Tests discarded large and negative gaps. Abrupt test process exit and SQLite reopening preserved the last checkpoint. | Resume from actual sleep and hibernation. |
| Discord restart and assets | An isolated Windows pipe verified the static image key, timestamps, ping, updates and clear. Tests cover disconnection and reconnects. Earlier live tests published and cleared text. | Confirm image keys, optional totals, reconnect and removal on a live profile. |
| Paint exit or crash | Process absence, observation failures, shutdown flush and presence clearing are covered by tests. | Repeat with real Paint closing unexpectedly in a disposable environment. |

### Dormant performance

**Follow-up** — The high working-set reading below did not repeat. Use the [controlled before and after measurements](known-issues.md#idle-memory-and-performance) for the current build.

A stripped Windows amd64 build ran for 25 seconds with a deliberately absent test executable name, default five-second dormant polling, SQLite enabled in an isolated directory and Discord disabled. After two seconds of warm-up, ten working-set samples across 20.154 seconds averaged 47.66 MiB and peaked at 47.67 MiB. Process CPU time rose by 15.625 ms, roughly 0.08% of one logical core. This short measurement excludes active OCR, live Discord traffic and long-running memory behavior.

Keep the build at release-candidate status until the outstanding live checks pass. See [Phase 3](phase-3-activity.md) and [Phase 4](phase-4-tracking.md) for manual activity and recovery procedures.
