# CSP Presence — Final Project Plan

> A lightweight, native Windows companion for Clip Studio Paint (written in Go) that publishes accurate, context-aware Discord Rich Presence and tracks per-artwork active drawing time without modifying CSP or uploading user artwork.

---

## 1. Vision & Guiding Principles

Build a quiet, dependable Windows background utility that artists can set up once and forget.

- **Accuracy over guesswork:** Never display fabricated metadata (dimensions, filenames, or fake drawing timers). If a field cannot be verified reliably, omit it or fall back cleanly.
- **Validate assumptions before building:** Clip Studio Paint has no public plugin API for external metadata queries. Prove process detection, window-title parsing, and metadata extraction in a tiny spike before writing the full app.
- **Privacy by default:** Never modify CSP files, never read/log keystrokes or mouse contents, never expose full filesystem paths to Discord, and never upload artwork previews to external servers.
- **Minimal footprint:** Single native Go binary, zero-CGO if practical, negligible idle CPU/RAM, no Electron or heavy UI frameworks.

---

## 2. Target Platform & Technical Stack

| Area | Choice | Notes |
|---|---|---|
| **Target OS** | Windows 10 / 11 (x64) | Primary target: Windows 11 |
| **Language** | Go | Fast, single-binary distribution, clean concurrency |
| **OS Integration** | Win32 APIs (`golang.org/x/sys/windows`) | Process list, foreground window, window title, `GetLastInputInfo`, named mutex |
| **Discord Integration** | Local Discord IPC / Rich Presence | Verified maintained Go RPC library or minimal local named-pipe (`\\.\pipe\discord-ipc-0..9`) client |
| **Persistence** | SQLite (`modernc.org/sqlite`) | Pure-Go driver avoids CGO/MinGW setup on Windows; WAL mode for crash safety |
| **Configuration** | TOML (`config.toml`) | Human-readable, validated with safe defaults |
| **Initial Interface** | Headless background process | System tray & settings UI deferred until core is rock-solid |

---

## 3. Core Activity State Model

One central **State Evaluator** consumes observations from isolated detectors (process, window/foreground, document, user input) and outputs a single canonical state. No module updates Discord directly.

| State | Condition | Discord Behavior | Time Tracking |
|---|---|---|---|
| `MainMenu` | Start is visible without Paint or has focus | In Main Menu · Picking or creating a canvas | No drawing time |
| `CSPClosed` | Paint is absent and no Start menu qualifies | Clear Rich Presence | Finalize & save open session |
| `CSPWorkspace` | CSP is running, but no active canvas/document is detected | Show workspace/browsing status | Pause (no active document) |
| `Drawing` | Active document detected, CSP is foreground, inactivity < idle threshold | Show active drawing status + session timer | **Accumulate active time** |
| `Idle` | Active document detected, CSP is foreground, inactivity ≥ idle threshold | Show idle status + last active indicator | Pause accumulation |
| `Background` | Active document detected, another app is foreground (e.g., browser, PureRef) | Show background/open-canvas status | Pause accumulation (configurable) |

### State Precedence & Transition Rules

1. `MainMenu` applies to the visible, restored Clip Studio Start main window when Paint is absent or Start has focus. Otherwise Paint's absence means `CSPClosed`.
2. `CSPWorkspace` applies when CSP is running but no active document can be identified.
3. `Background` applies when a document is open but CSP is not the foreground window. **Do not mark the user as AFK/Idle just because they switched to a reference window or browser.**
4. `Drawing` applies when CSP is foreground and system inactivity is below `idle_threshold_minutes` (default: **5 minutes**).
5. `Idle` applies when CSP is foreground and inactivity meets or exceeds `idle_threshold_minutes`.
6. Any user input while CSP is foreground immediately transitions `Idle` → `Drawing`; focusing CSP with recent input transitions `Background` → `Drawing`.

---

## 4. Discord Rich Presence Design

Discord IPC updates are **diffed and rate-limited** (Discord enforces roughly one presence update per ~15 seconds; avoid redundant updates when state and visible fields have not changed). Respect Discord's field length limits (128 bytes per text field).

### State-by-State Presence Layout

- **`MainMenu`** (Clip Studio Start)
  - **Details:** `In Main Menu`
  - **State:** `Picking or creating a canvas`
  - **Timestamp:** None

- **`CSPWorkspace`** (CSP open, no canvas)
  - **Details:** `Browsing Clip Studio`
  - **State:** `No active canvas`
  - **Large Image:** Static CSP logo asset (pre-uploaded in Discord Developer Portal)
  - **Timestamp:** None

- **`Drawing`** (Active canvas, foreground, not idle)
  - **Details:** `Drawing: <document name>` (or `Currently Drawing` if `show_document_name = false`)
  - **State:** `<width> × <height> px` when known. With `show_project_time = true`, show `Work time: <Xh Ym>` from [Paint's selected row](phase-6a-tray.md#v05-paint-work-time). Omit unavailable readings. Without row setup, label the local total `Tracked: <Xh Ym>`.
  - **Large Image:** Static CSP logo asset
  - **Timestamp:** Current active session start (represents *this session*, never lifetime total)

- **`Idle`** (Active canvas, foreground, inactive ≥ threshold)
  - **Details:** `Canvas: <document name>` or `Canvas open`
  - **State:** `Idle / AFK`
  - **Timestamp:** Cleared (do not keep ticking an active timer while AFK)

- **`Background`** (Active canvas, another app foreground)
  - **Details:** `Canvas: <document name>` or `Canvas open`
  - **State:** `In background`
  - **Timestamp:** Cleared or paused depending on whether background time is counted

- **`CSPClosed`**
  - Clear Rich Presence completely.

> **Why dynamic artwork thumbnails are excluded:** Discord Rich Presence IPC cannot load local image files from disk—it only accepts pre-uploaded Discord Application Asset keys or public `https://` URLs. Displaying per-artwork thumbnails would require uploading artwork to a remote host, which conflicts with the privacy-first, local-only design.

---

## 5. Core Features & Technical Specifications

### 5.1 Lifecycle & Single-Instance Model

To resolve the tension between *"starts automatically when CSP opens"* and *"exits when CSP closes"*:

- **Default mode — Resident lightweight watcher (`exit_when_csp_closes = false`):**
  - Starts optionally with Windows login (Registry `HKCU\...\Run` or Task Scheduler).
  - While CSP is closed, stays dormant with a low-frequency process check (e.g., every 3–5 seconds), using minimal memory and near-zero CPU.
  - Detects Start and Paint independently. Flushes SQLite when Paint exits, then returns to the menu card if Start is visible or clears presence otherwise.
- **Optional mode — One-shot / launcher mode (`exit_when_csp_closes = true`):**
  - Intended for users who run the tool via a custom CSP shortcut/wrapper and want the process to terminate completely after CSP closes.
- **Single-instance guard:** Acquire a Windows named mutex (`Local\CSPPresenceSingleton`) on startup so duplicate instances exit cleanly instead of fighting over Discord IPC and SQLite.

### 5.2 Process & Window Monitoring

- Distinguish **`CLIPStudioPaint.exe`** (the painting application) from **`CLIPStudio.exe`** (the Clip Studio hub/launcher). Confirm exact process names and window classes in Phase 0.
- Identify the main CSP window reliably, check foreground focus via `GetForegroundWindow` + `GetWindowThreadProcessId`, and ignore transient child/tool dialogs where appropriate.
- Handle CSP crashes, forced termination, and Discord restarts without crashing the companion.

### 5.3 Document Detection & Metadata

Isolate all CSP-specific detection behind a `document.Detector` interface so tactics can evolve without touching the tracker or Discord modules.

- **Document name:** Parse from the CSP window title (strip paths, dirty-save asterisks like `*`, zoom percentages, or color-mode suffixes—exact format verified in Phase 0). Handle unsaved canvases (e.g., `Illustration1`) gracefully.
- **Canvas dimensions (stretch until verified in Phase 0):** `.clip` files contain an embedded SQLite chunk (`Canvas` table with `CanvasWidth`/`CanvasHeight`), *but* reading it requires knowing the full file path on disk, which window titles typically do not expose. Investigate read-only path/metadata discovery in Phase 0; if unreliable, omit dimensions in v1 rather than using brittle hacks.
- **Multiple open documents:** Always track whichever document is currently active in the CSP window—never assume the first opened document remains active.

### 5.4 Activity & Idle Detection

- Use Windows `GetLastInputInfo` to compute elapsed milliseconds since the last user input event (keyboard, mouse, or pen/tablet input—verify pen/tablet drivers update `GetLastInputInfo` in Phase 0!).
- Never install global keyloggers or read input payloads.
- Combine foreground status + `GetLastInputInfo` to drive `Drawing` / `Idle` / `Background`.

### 5.5 Time Tracking, Crash Recovery & Sleep Safety

Track **active drawing time** (with optional config to include background time), keeping three values distinct:
1. **Current session active seconds** (this continuous work period)
2. **Total project active seconds** (cumulative across all sessions in SQLite)
3. **Last active timestamp**

**Reliability safeguards:**
- **SQLite is the sole source of truth**—never derive cumulative totals from Discord timestamps.
- **Monotonic tick accounting + sleep/hibernate protection:** Accumulate elapsed time on each monitor tick using monotonic clock deltas, and **discard or cap any single delta larger than `3 × monitor_interval`** (e.g., > 10s). This prevents system sleep/hibernation from falsely adding hours to a drawing.
- **Periodic checkpointing:** Flush active session progress to SQLite every ~30–60 seconds *and* immediately on state transitions (pause, document switch, CSP exit, graceful shutdown). On startup, safely close any unclosed (`ended_at IS NULL`) session left by a prior crash without fabricating time during the outage.
- **Document identity hierarchy:**
  1. Normalized file path (if reliably retrievable), else
  2. Normalized document display name (documented limitation: duplicate filenames in different folders merge unless path is known).
  - Unsaved documents (`Illustration1`, etc.) can be tracked ephemerally in-session or persisted under a configurable policy (`track_unsaved_documents = false` by default to avoid polluting the database).

---

## 6. Architecture & Project Structure

```text
csp-discord-presence/
├── cmd/
│   └── csp-presence/
│       └── main.go              # Entrypoint, single-instance mutex, signal handling
├── internal/
│   ├── app/
│   │   └── runner.go            # Main loop, tick orchestration, sleep-gap guard
│   ├── monitor/
│   │   ├── process.go           # CSP process detection (Windows)
│   │   ├── window.go            # Main window & foreground detection
│   │   └── state.go             # Central finite state machine evaluator
│   ├── document/
│   │   ├── detector.go          # Detector interface + title parser
│   │   └── metadata.go          # Optional read-only canvas dimension lookup
│   ├── activity/
│   │   └── idle.go              # Windows GetLastInputInfo wrapper
│   ├── tracker/
│   │   └── tracker.go           # Session lifecycle, checkpointing, project totals
│   ├── storage/
│   │   ├── sqlite.go            # SQLite connection (WAL), migrations, CRUD
│   │   └── schema.sql           # Versioned schema
│   ├── discord/
│   │   ├── client.go            # Local RPC connection + reconnect backoff
│   │   └── presenter.go         # Maps canonical state -> Discord payload + diffing
│   └── config/
│       └── config.go            # TOML loader, defaults, validation
├── assets/                      # Reference icons for Discord Developer Portal
├── go.mod
├── config.example.toml
└── README.md
```

### Provisional SQLite Schema

```sql
CREATE TABLE IF NOT EXISTS projects (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    document_key TEXT NOT NULL UNIQUE,
    document_name TEXT NOT NULL,
    document_path TEXT,
    canvas_width INTEGER,
    canvas_height INTEGER,
    total_active_seconds INTEGER NOT NULL DEFAULT 0,
    created_at TEXT NOT NULL,
    last_active_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS sessions (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    project_id INTEGER NOT NULL,
    started_at TEXT NOT NULL,
    ended_at TEXT,
    active_seconds INTEGER NOT NULL DEFAULT 0,
    FOREIGN KEY (project_id) REFERENCES projects(id)
);

CREATE INDEX IF NOT EXISTS idx_sessions_project_id ON sessions(project_id);
CREATE INDEX IF NOT EXISTS idx_sessions_open ON sessions(ended_at) WHERE ended_at IS NULL;
```

### Starter Configuration (`config.toml`)

```toml
[general]
start_with_windows = false
exit_when_csp_closes = false
log_level = "info"
title_ocr = false

[process]
executable_names = ["CLIPStudioPaint.exe"]

[discord]
enabled = true
application_id = ""             # Blank uses the public ID in configured releases
show_document_name = false
show_canvas_dimensions = true
show_project_time = false
csp_logo_asset_key = ""
csp_workspace_asset_key = ""
# Optional static buttons (max 2) can be added post-MVP

[activity]
idle_threshold_minutes = 5
monitor_interval_seconds = 2
dormant_interval_seconds = 5    # Polling interval while CSP is closed

[tracking]
enabled = true
count_background_time = false
count_idle_time = false
track_unsaved_documents = false
checkpoint_interval_seconds = 60
```

---

## 7. Phased Development Roadmap

Each phase ends with a concrete, verifiable outcome. Do not skip Phase 0.

### Phase 0 — Feasibility Spike (De-risk First)
- [ ] Confirm exact CSP process names (`CLIPStudioPaint.exe` vs `CLIPStudio.exe`) and window class/title behavior on the target Windows machine.
- [ ] Observe CSP window titles across: home/workspace (no canvas), unsaved canvas, saved `.clip` / `.psd`, dirty unsaved edits (`*`), multiple open tabs, and detached/floating windows.
- [ ] Verify whether drawing tablet/stylus input updates Windows `GetLastInputInfo` reliably.
- [ ] Evaluate whether canvas dimensions (or full `.clip` file paths) can be read safely and read-only; explicitly decide *in or out* for v1.
- [ ] Verify local Discord IPC connectivity from Go and confirm Rich Presence field limits and update cadence.

**Deliverable:** Short feasibility notes + throwaway Go probe confirming every Windows/CSP/Discord assumption.

### Phase 1 — Minimal Presence & Core Skeleton
- [x] Initialize Go module, project structure, logging, and Windows single-instance mutex.
- [x] Implement CSP process monitor (`CSPClosed` vs running).
- [x] Implement Discord RPC client with automatic reconnect/backoff when Discord is closed or restarted.
- [x] Publish basic static CSP Rich Presence when CSP runs and clear it when CSP exits.

See the [Phase 1 verification log](./phase-1-presence.md) for live and simulated coverage.

**Milestone:** Opening CSP sets Discord status; closing CSP clears it; Discord restarts recover automatically.

### Phase 2 — Window, Workspace & Document Detection
- [x] Detect the main Paint window and distinguish workspace from a document when a reliable title is available.
- [x] Implement `document.Detector` to parse and normalize active document names.
- [x] Handle document changes, closing the last canvas and unsaved canvases when their titles are recognizable.
- [x] Use pixel dimensions only from the verified floating window format. Omit OCR-derived dimensions.

See [Phase 2 findings](./phase-2-documents.md) for the opt-in title-bar OCR exception, manual label and limitations. The original prohibition on reading canvas pixels remains in force.

**Milestone:** Discord presence accurately reflects workspace vs active document and updates on tab switches.

### Phase 3 — Foreground, Idle & Central State Machine
- [x] Implement foreground window detection and `GetLastInputInfo` idle detector.
- [x] Wire all signals through the central `StateEvaluator` (`CSPClosed`, `CSPWorkspace`, `Drawing`, `Idle`, `Background`).
- [x] Add presence diffing and rate-limit awareness in `discord.Presenter`.

See the [Phase 3 verification log](./phase-3-activity.md) for the local preview, timer semantics and handling of incomplete observations.

**Milestone:** Switching to a reference browser shows `Background`; stepping away past the threshold shows `Idle`; returning resumes `Drawing`.

### Phase 4 — SQLite Persistence & Active Time Tracking
- [x] Implement SQLite store (`modernc.org/sqlite`, WAL mode, schema migrations).
- [x] Track active drawing seconds per project with sleep/hibernate delta clamping.
- [x] Add periodic checkpointing, clean session closure, and crash recovery on startup.
- [x] Display formatted cumulative project time in Discord presence (when enabled).

See the [Phase 4 verification log](./phase-4-tracking.md) for the implemented schema, name-based identity, private defaults and manual checks.

**Milestone:** Active drawing time persists accurately across document switches, restarts, sleep cycles, and crashes.

### Phase 5 — Configuration, Lifecycle & Release Polish
- [x] Implement TOML config loading, validation, and safe defaults.
- [x] Support both resident watcher mode (optional Windows startup registration) and `--exit-on-close` mode.
- [ ] Run full edge-case test matrix and verify low idle CPU/memory usage.
- [x] Write `README.md` covering setup, Discord App ID/assets, configuration, troubleshooting, and uninstall.
- [x] Build release Windows `.exe`.

See the [Phase 5 verification matrix](./phase-5-release.md) for automated coverage, the idle measurement and remaining desktop checks.

**Milestone:** Daily-driver v1.0 utility ready for unattended use.

### Phase 6 — Post-v1.0 Enhancements (Optional)
Release these enhancements only after v1.0 is stable in daily use.
- [Phase 6A preview](./phase-6a-tray.md) adds a system tray icon with privacy, pause, today's stats and exit. From v0.1.1, the portable app opens in the tray by default.
- Manual workflow tags (`Sketching`, `Lineart`, `Coloring`, `Rendering`).
- Optional Discord Rich Presence buttons (e.g., portfolio/social links).
- Local CLI or lightweight stats export (daily/weekly hours per artwork).
- Windows installer / auto-update mechanism.

### Future feature — Canvas Preview (tentative v5.0 or later)

Deferred. Revisit around v5.0 at the earliest. No release is scheduled.

- Offer manual on-demand tray actions (**Upload Canvas Preview** / **Update Canvas Preview** / **Remove Canvas Preview**), off until clicked, to replace the Discord logo with a compressed PNG snapshot of the artwork. Exclude Paint controls and the surrounding desktop.
- Capture and upload only when the user explicitly clicks **Upload Canvas Preview** (or **Update Canvas Preview**). Keep that snapshot unchanged through drawing, saves, and switching away from Paint until the user updates or removes it.
- Before implementation, revisit the local-only privacy rule and verify reliable canvas boundaries and entry detection. Explain external sharing and possible Discord caching before enabling previews.
- Use the artist's own **dedicated empty Supabase project** with a `public = true` `csp-previews` Storage bucket (`<= 256 KiB` PNG) and **zero `storage.objects` policies** (so anonymous listing, uploads, overwrites, and deletes remain blocked). The desktop app uploads only a compressed thumbnail under an unguessable 128-bit random filename (`<32-hex>.png`, producing a ~115-character public GET URL, because Discord RPC rejected 400-char Supabase signed URLs with `code 4000`). This design needs no shared proxy or Supabase Auth; users who keep the logo need no Supabase account.
- Use Storage-only authentication with the user's own Supabase Secret key (`sb_secret_...`) in that dedicated empty project (never reuse a project containing other data). Store credentials privately in `%LOCALAPPDATA%\CSPPresence` on this PC only, keep both the key and preview URLs out of logs, and guide users through configuring or forgetting them in the system tray.
- Request deletion on canvas exit, pause, hiding activity, disabling previews, or quitting, and retry missed deletions after a crash so thumbnails do not linger in storage.
- Test Discord rendering, caching, cleanup, and bandwidth with a synthetic image before considering real artwork. Use the logo when capture or storage fails. Keep activity cleared when sharing is hidden or paused.

---

## 8. Explicitly Out of Scope for v1.0

- Full desktop GUI / Electron app.
- Dynamic per-artwork Discord thumbnails (blocked by Discord RPC requiring public URLs).
- Modifying CSP installation files, injecting DLLs, or automating CSP tools.
- Reading/capturing canvas pixels, screenshots, or individual brush strokes.
- Cloud sync, user accounts, or external web servers.
- Automatic AI/heuristic detection of drawing stages (sketch vs render).

---

## 9. Key Technical Risks & Mitigations

| Risk | Mitigation |
|---|---|
| CSP window title varies across versions/locales or omits document name in certain UI modes | Verify in Phase 0; isolate parsing behind `document.Detector`; fall back gracefully to generic status |
| Canvas dimensions cannot be retrieved without full file path | Keep dimensions optional; omit cleanly rather than using fragile memory scraping |
| Drawing tablet/pen drivers might not reset `GetLastInputInfo` | Test explicitly with actual tablet hardware in Phase 0; keep `activity.Detector` behind an interface |
| System sleep/hibernate inflates elapsed time | Use monotonic tick deltas and clamp/ignore gaps > `3 × monitor_interval` |
| App crash loses accumulated time or leaves orphaned open session | Periodic SQLite checkpoints + WAL mode + startup recovery for `ended_at IS NULL` rows |
| Discord IPC disconnects or rate-limits rapid tab switching | Reconnect loop with exponential backoff; debounce/diff outgoing presence payloads |
| Multiple instances run simultaneously | Windows named mutex enforced at startup |

---

## 10. Verification Checklist & v1.0 Definition of Done

### Required Test Scenarios
- [ ] Launch companion while CSP is already open; launch CSP while companion is already running.
- [ ] Open CSP with no canvas (`CSPWorkspace`) → open unsaved canvas → open saved `.clip` file.
- [ ] Switch rapidly between multiple open documents and verify Discord debouncing + time attribution.
- [ ] Save an unsaved document under a real name; rename/reopen an existing artwork on another day.
- [ ] Switch to a browser/reference app (`Background`) and return before idle threshold.
- [ ] Leave CSP foreground untouched past idle threshold (`Idle`), then resume drawing with mouse and stylus.
- [ ] Put Windows to sleep/hibernate mid-session, wake up, and verify no phantom time was added.
- [ ] Close/restart Discord while CSP remains open; start companion with Discord completely closed.
- [ ] Force-kill (`taskkill /F`) companion mid-session and verify SQLite integrity + clean recovery on restart.
- [x] Attempt to launch a second instance and verify single-instance guard exits cleanly.
- [ ] Close CSP normally and via crash; verify presence clears and totals flush.

### v1.0 Definition of Done
1. All six states (`MainMenu`, `CSPClosed`, `CSPWorkspace`, `Drawing`, `Idle`, `Background`) transition accurately and update/clear Discord Rich Presence reliably.
2. Active document name displays cleanly when verifiable (with privacy toggle), and unverified fields (such as dimensions) are omitted rather than guessed.
3. Active drawing time pauses during idle/background, ignores sleep gaps, survives crashes/restarts, and persists accurately in SQLite.
4. Handles Discord and CSP restarts, missing config, and duplicate launch attempts without crashing.
5. Runs quietly in the background with minimal CPU/RAM, never modifies CSP files, and includes complete setup/removal documentation in `README.md`.
