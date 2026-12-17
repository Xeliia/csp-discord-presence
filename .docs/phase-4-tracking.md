# Phase 4 — Project time and recovery

This phase log records the original implementation. See the [reliability and privacy follow-up](quality-of-life.md) for current project identity, history controls and retry behavior.

Implemented on Windows x64 on 2026-12-17. The companion remains a resident console watcher. Start it once and leave it running across Paint launches. Stop it with Ctrl+C to finish the current session and clear Discord presence.

## Local history and Discord

The normal watcher creates `%LOCALAPPDATA%\CSPPresence\history.db`. The database contains readable project names, canvas dimensions when verified, UTC timestamps and durations. Treat it and any adjacent SQLite WAL and shared memory files as private. The watcher never opens a .clip file.

| Flag | Effect |
|---|---|
| `-tracking=false` | Leave the database untouched and omit project totals. The session timer still works. |
| `-preview` | Log local state changes only. Skip Discord and history, even with tracking flags. |
| `-title-ocr` | Allow local title-strip recognition for docked canvases. Recognized names can enter history. |
| `-track-unsaved` | Include common default names, which may be reused across drawings. |
| `-show-project-time` | While drawing, share the saved total plus the current period, rounded down to minutes. Positive totals below a minute show `Total: <1m`. |
| `-show-document-name` | Independently allow names in Discord activity. |

These are command-line options. The example TOML is a design reference until Phase 5.

### Which project gets credit?

The detector supplies a display name without a reliable file path. The tracker trims and lowercases the name for the key, with a `name:` prefix. Native floating captions may also supply dimensions. Neither dimensions nor a manual public alias contribute to identity. A renamed drawing or OCR mistake can start a separate history. Same-named drawings in separate folders can merge.

Paint's star indicates edits. It cannot establish whether a file has ever been saved. By default the tracker skips Illustration, Untitled and Canvas with optional numeric suffixes. A saved file using one of those names is also skipped. Localized or custom unsaved names may be recorded. An unnamed or unconfirmed canvas never gets a project total.

### Timing and recovery

1. The runner evaluates Paint before checking Discord. A new drawing period opens a session and reads the existing total from SQLite. Discord cooldowns, pipe failures and reconnections have no effect on accounting.
2. Only adjacent Drawing samples for the same canvas earn time. The tracker uses monotonic elapsed time. A negative interval or a gap over six seconds on either the monotonic or wall clock breaks continuity. Focus and recent input are an estimate of activity.
3. Each minute of active time triggers a checkpoint. The store updates the session and project in one transaction, crediting only the time since the previous save. Durations retain fractions of a second across sessions. See the [schema](architecture.md#5-sqlite-schema-v1).
4. Switching canvases, leaving Drawing, losing a reading, closing Paint or stopping the watcher ends the session at its last confirmed sample. The unconfirmed edge can cost about one poll. The next drawing period starts a new Discord timer.
5. After an abrupt exit, startup sets unfinished sessions' end times to their last checkpoint. Up to roughly a minute of unsaved time may be lost. No downtime is credited. A storage failure logs a warning and leaves presence running without project totals. Correct the local storage issue and restart to resume tracking.

## Verification

- Go module verification, all Go tests, vet and CGO-disabled builds of the watcher and probe passed. The built watcher ran in preview with tracking disabled.
- A child test process exited abruptly after committing one minute to a temporary database. Reopening passed SQLite's integrity check, closed the session at its checkpoint and restored exactly one minute after a simulated day away.
- Tests covered future schema rejection, WAL and foreign keys, duplicate and decreasing checkpoints, transaction rollback on a failed project update, fractional seconds, default names, aliases, private totals, formatting and preview isolation.
- An integration test ran the watcher against temporary SQLite history with simulated Paint observations and Discord offline. Two projects retained eight and six seconds respectively through idle, background, a canvas change, a long gap, a failed observation, Paint exit and watcher shutdown. Reopening restored the total with a fresh Discord timer.

## Remaining Windows checks

Real sleep and the appearance of project totals on a live Discord profile remain unverified. The following optional check publishes activity. Use a uniquely named disposable canvas and an application ID configured as described in the [README](../README.md).

```powershell
.\bin\csp-presence.exe -title-ocr -show-project-time -idle-threshold 20s
```

1. Keep the canvas active for over a minute. Allow the Discord update interval of 15 seconds. Expect the total to reach one minute without exposing the name.
2. Switch applications, return, then wait until Idle. Resume drawing and check that the current timer restarts while the project total continues.
3. Sleep Windows for several minutes, resume and check that the total excludes the gap. Use Ctrl+C and relaunch to check persistence.
4. For a repeatable crash check without touching live history or Discord, run `go test -count=1 ./internal/storage -run TestCrashRecovery`.
