# Phase 1 — Minimal presence

Implemented and tested on Windows x64 on 2026-12-17. See the [quick start](../README.md) for building and running.

## Behavior

- `cmd/csp-presence` uses the session-local mutex `Local\CSPPresenceSingleton` and releases its handle on exit. The command-line ID overrides `CSP_DISCORD_APP_ID`, which overrides a build-time default. A missing or invalid numeric ID produces a startup error. The process reads no local setup notes or TOML.
- `internal/monitor` uses Tool Help process snapshots and session IDs. Only `CLIPStudioPaint.exe` in the current Windows session triggers presence. The diagnostic probe shares this scanner and can also identify the hub.
- `internal/app` checks every five seconds while Paint is closed and every two seconds while running. A failed snapshot preserves the previous activity. A verified Paint exit clears the activity, resets retries and resumes dormant polling. Ctrl+C clears the activity and exits.
- `internal/discord` connects to local IPC pipes 0–9, verifies READY, then publishes the fixed detail **In Clip Studio Paint**. It checks the command and nonce on each reply. A dead pipe triggers reconnection. Failed attempts back off from 2 to 4, 8, 16 and finally 30 seconds. Unchanged activity is never periodically republished.
- A blocking read on the synchronous Windows pipe can prevent a subsequent write. A local duplex pipe test reproduced this during development. The watcher now uses `PeekNamedPipe` to check for a closed connection or a pending ping without holding a read open. Each exchange has a five-second timeout.

## Verification

| Check | Result |
|---|---|
| `go test -count=1 ./...`, `go vet ./...`, CGO-disabled builds of both commands | Passed |
| Local Windows duplex pipe with simulated Discord | Handshake, exact payload, ping/pong, clear and disconnect passed |
| Watcher with simulated Paint and Discord transitions | Closed startup, launch, repeated samples, snapshot failure, Paint exit/reopen, reconnect, capped retries and canceled context passed |
| Windows duplicate-launch guard | Passed with a held named mutex |
| Live Paint 4.0.3 and Discord desktop | A 16-second run detected Paint, received a publish acknowledgement and received a clear acknowledgement on timed shutdown |

The live check did not force-close either desktop app or verify what another Discord account saw. The probe's earlier pen and title observations are in [Phase 0](phase-0-feasibility.md).

## Remaining manual checks

1. With work saved and Paint closed, run the companion. Open just the hub and verify no activity. Open Paint and allow five seconds for detection.
2. Launch the companion again. Check that the second instance reports an existing watcher and exits.
3. Quit Discord completely with Paint still open. Reopen Discord and allow up to a retry interval for the activity to return.
4. Close Paint normally. Verify the presence clears, then reopen Paint and stop the watcher with Ctrl+C. Check that Discord clears again.

## Next milestone

Investigate an observable distinction between workspace and active document in a restored Paint window. The generic caption persisted with an open canvas during Phase 0. Verify tab changes and floating windows before adding a document detector. Keep the current generic presence when metadata is inconclusive.
