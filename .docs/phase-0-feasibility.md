# Phase 0 — Feasibility Investigation Log

Complete and record these checks on a Windows machine with Clip Studio Paint and Discord installed before building Phase 1+.

---

## 1. CSP Process & Window Behavior

- [ ] **Exact paint executable name(s):** _TBD (expected: `CLIPStudioPaint.exe`)_
- [ ] **Clip Studio hub executable name:** _TBD (expected: `CLIPStudio.exe` — confirm we ignore it)_
- [ ] **Main window class name:** _TBD_
- [ ] **Behavior with floating tool windows / dialogs:** _TBD_

## 2. CSP Window Title Samples

Record verbatim window titles observed in each scenario:

| Scenario | Observed Window Title | Notes |
|---|---|---|
| Workspace / no canvas open | _TBD_ | |
| New unsaved canvas | _TBD_ | |
| Saved `.clip` file (clean) | _TBD_ | |
| Saved `.clip` file (unsaved edits / dirty) | _TBD_ | |
| Saved `.psd` / `.png` file | _TBD_ | |
| Multiple tabs open (switching active tab) | _TBD_ | |
| Detached / floating canvas window | _TBD_ | |

## 3. Input & Stylus Idle Detection

- [ ] Does mouse/keyboard input reset `GetLastInputInfo`? _TBD_
- [ ] Does drawing tablet / stylus input (Wintab & Tablet PC / Windows Ink modes in CSP) reset `GetLastInputInfo`? _TBD_

## 4. Canvas Dimensions & File Path Feasibility

- [ ] Does the window title or any accessible CSP metadata expose canvas dimensions? _TBD_
- [ ] Can the full `.clip` file path be discovered reliably and read-only (without locking or modifying files)? _TBD_
- [ ] **v1 Decision (In / Out):** _TBD — omit dimensions in v1 if unreliable_

## 5. Discord Local IPC Verification

- [ ] Discord Developer Portal application created & CSP logo asset uploaded? _TBD_
- [ ] Verified Go Discord IPC connection over `\\.\pipe\discord-ipc-*`? _TBD_
- [ ] Confirmed reconnect behavior after closing and reopening Discord? _TBD_
- [ ] Selected Go RPC library (or custom minimal IPC client): _TBD_
