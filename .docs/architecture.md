# Architecture Reference

This document captures the technical design, module contracts, and platform constraints for **CSP Presence** so development stays consistent across devices and sessions.

---

## 1. High-Level Data Flow

Modules report raw observations; **only** the central state evaluator decides the canonical activity state, and **only** the Discord presenter publishes updates (with diffing and rate-limit awareness).

```mermaid
flowchart LR
    subgraph Detectors["OS & App Detectors (Read-Only)"]
        P["monitor/process<br/>CSP running?"]
        W["monitor/window<br/>Foreground & title"]
        D["document/detector<br/>Name & optional dims"]
        A["activity/idle<br/>GetLastInputInfo"]
    end

    E["monitor/state<br/>EvaluateState()"]
    R["app/runner<br/>Tick loop & sleep-gap guard"]
    T["tracker<br/>Session & cumulative time"]
    S["storage/sqlite<br/>WAL SQLite DB"]
    DP["discord/presenter<br/>Diff & rate-limit"]
    DC["discord/client<br/>Local IPC pipe"]
    UI["tray<br/>Optional Windows menu"]

    P --> R
    W --> R
    D --> R
    A --> R
    R --> E
    E --> T
    T <--> S
    E --> DP
    T --> DP
    DP --> DC
    UI <-->|Controls and status| R
    S -->|Daily totals on demand| UI
```

---

## 2. Canonical State Machine

Implemented in [`internal/monitor/state.go`](../internal/monitor/state.go).

```mermaid
stateDiagram-v2
    [*] --> CSPClosed
    CSPClosed --> MainMenu : Start visible
    MainMenu --> CSPClosed : Start hidden and Paint closed
    MainMenu --> Drawing : Paint focused with canvas
    MainMenu --> CSPWorkspace : Empty Paint workspace
    Drawing --> MainMenu : Start foreground or Paint exits to Start
    CSPClosed --> CSPWorkspace : CSP starts (no canvas)
    CSPClosed --> Drawing : CSP starts with canvas focused
    CSPWorkspace --> Drawing : Canvas opened & CSP focused
    CSPWorkspace --> Background : Canvas opened, other app focused
    Drawing --> Background : User switches window (e.g. browser/PureRef)
    Background --> Drawing : User focuses CSP + recent input
    Drawing --> Idle : Inactivity >= idle_threshold
    Idle --> Drawing : User input while CSP focused
    Idle --> Background : User switches window
    Drawing --> CSPWorkspace : Last canvas closed
    Background --> CSPWorkspace : Last canvas closed
    Idle --> CSPWorkspace : Last canvas closed
    CSPWorkspace --> CSPClosed : CSP exits
    Drawing --> CSPClosed : CSP exits
    Background --> CSPClosed : CSP exits
    Idle --> CSPClosed : CSP exits
```

**Precedence order (strict):**
0. `MainMenu` — Clip Studio Start has a visible, restored main window and either Paint is absent or Start has focus. No project or timer is published.
1. `CSPClosed` — Paint is absent and no menu qualifies.
2. `CSPWorkspace` — CSP running, empty workspace positively identified.
3. `Background` — Document open, another window has focus (never treated as AFK).
4. `Idle` — Document open, CSP has focus, inactivity ≥ `idle_threshold`.
5. `Drawing` — Document open, CSP has focus, inactivity < `idle_threshold`.

An inconclusive reading while Paint runs yields an empty `ActivityState` sentinel, logged as `Unconfirmed`. This suppresses the drawing timer and preserves generic presence. [Phase 3](./phase-3-activity.md) describes window identity checks, the session timer and the local preview.

---

## 3. Planned Package Layout

| Package | Responsibility | OS-Specific? |
|---|---|---|
| `cmd/csp-presence` | Entrypoint, option precedence, explicit login registration, Windows named mutex (`Local\CSPPresenceSingleton`), signal/shutdown wiring | Windows |
| `internal/app` | Main tick loop, dormant vs active polling intervals, sleep/hibernate gap guard | No |
| `internal/tray` | Notification icon, menu labels and actions, console detachment, BYO Supabase & Canvas Area calibration | Native events on Windows |
| `internal/preview` | Optional BYO Supabase Storage client, in-memory PNG thumbnail capture/downscaling, region store, crash cleanup | Capture: Yes (`_windows.go`) |
| `internal/monitor` | Process detection, foreground/main window inspection, pure `EvaluateState()` | Process/Window: Yes (`_windows.go`); State: No |
| `internal/document` | Canvas selection, native title parser, optional title recognition and a separately calibrated [Work time row](phase-6a-tray.md#v05-paint-work-time). No artwork files are read. | OCR on Windows |
| `internal/activity` | `GetLastInputInfo` wrapper returning elapsed time since last user input | Yes (`_windows.go`) |
| `internal/tracker` | Active session lifecycle, monotonic tick accumulation, periodic checkpoints, crash recovery | No |
| `internal/storage` | Pure-Go SQLite (`modernc.org/sqlite`) in WAL mode, migrations, CRUD | No |
| `internal/discord` | Local Discord IPC pipe client with reconnect backoff + `Presenter` payload diffing | Pipe path: Windows |
| `internal/config` | TOML config loading, validation, safe defaults | No |

---

## 4. Key Engineering Invariants

1. **Zero-CGO Windows builds:** Prefer `golang.org/x/sys/windows` and `modernc.org/sqlite` so `go build` works cleanly on any Windows dev machine without MinGW/GCC.
2. **Sleep / hibernate safety:** Never blindly add `wall_now - prev_wall` to active drawing time. Track monotonic tick deltas and ignore/cap any single tick gap `> 3 × monitor_interval`.
3. **Crash recovery:** Checkpoint active sessions to SQLite periodically (default every 60s) and immediately on state transitions. A leftover WAL triggers database recovery at startup. Otherwise open SQLite on the first eligible canvas. Every open closes unfinished rows at their last checkpoint. Release the connection after the final session flush when Paint closes.
   - Busy, locked and full errors retain a frozen checkpoint for retry. Exclude paused time and start a fresh session on recovery.
   - [Local identity and privacy](quality-of-life.md) are resolved before writing a project. The Discord presenter never receives private IDs. History commands use the watcher mutex and verify the session selection and destination before committing edits.
4. **Discord RPC constraints:**
   - Local IPC pipe on Windows: `\\.\pipe\discord-ipc-0` through `discord-ipc-9`.
   - Match the optional Discord username on READY before sending activity. Pin the selected account ID in memory for the current run. Close mismatched pipes without setting or clearing activity.
   - Text fields are capped at 128 bytes.
   - Rate limit is ~1 `SET_ACTIVITY` update per 15s—always diff payloads before sending.
   - Images require pre-uploaded Discord Developer Portal asset keys or public HTTPS URLs (no local file paths). Optional Canvas Preview uploads an in-memory PNG (`<= 256 KiB`) on demand to the user's own non-listable `csp-previews` Supabase bucket (`<32hex>.png`, ~115-char URL) and sets `small_image` to `Presenter.Logo` when configured.
5. **Lifecycle modes:**
   - Default (`exit_when_csp_closes = false`): Resident lightweight watcher polling lazily (every ~5s) while CSP is closed, ramping up when CSP starts.
   - Optional (`exit_when_csp_closes = true`) waits for the first successful Paint detection, then exits after a confirmed closure.
   - Startup registration uses `-startup apply` with a saved TOML file. Ordinary launches and preview never write registry settings.
   - [Tray mode](./phase-6a-tray.md) is the default from v0.1.1. One Windows message thread passes requests through a synchronized status snapshot and a buffered wake signal. The runner owns all Discord operations and history writes. Hide suppresses publishing. Pause also ends local timing and switches to process checks only. Neither changes the configured tracking policy.

---

## 5. SQLite schema v1

The [storage package](../internal/storage/sqlite.go) applies the initial migration inside a transaction and rejects newer schema versions. The single-instance watcher opens one SQLite writer with WAL and foreign keys enabled. It restores unfinished sessions at their last checkpoint. The tray opens a short-lived read-only connection for today's timing data when history exists. See [Phase 4](./phase-4-tracking.md) for timing and identity rules.

```sql
CREATE TABLE projects (
    id INTEGER PRIMARY KEY,
    document_key TEXT NOT NULL UNIQUE,
    document_name TEXT NOT NULL,
    canvas_width INTEGER,
    canvas_height INTEGER,
    total_active_ns INTEGER NOT NULL DEFAULT 0 CHECK(total_active_ns >= 0),
    total_active_seconds INTEGER GENERATED ALWAYS AS (total_active_ns / 1000000000),
    created_at TEXT NOT NULL,
    last_active_at TEXT NOT NULL
);

CREATE TABLE sessions (
    id INTEGER PRIMARY KEY,
    project_id INTEGER NOT NULL REFERENCES projects(id),
    started_at TEXT NOT NULL,
    checkpoint_at TEXT NOT NULL,
    ended_at TEXT,
    active_ns INTEGER NOT NULL DEFAULT 0 CHECK(active_ns >= 0),
    active_seconds INTEGER GENERATED ALWAYS AS (active_ns / 1000000000)
);

CREATE INDEX idx_sessions_project_id ON sessions(project_id);
CREATE INDEX idx_sessions_open ON sessions(ended_at) WHERE ended_at IS NULL;
PRAGMA user_version = 1;
```
