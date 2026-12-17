# Reliability and privacy before Phase 6

Windows x64 follow-up on 2026-12-17. This milestone addresses the [known issues](known-issues.md) that can be improved and checked locally. No test required a real drawing, profile update, sign-in change or interruption to Windows. The [user guide](../README.md#keep-names-out-of-new-history) covers the new switches and history commands.

## Changes

### Stable canvas readings

A new OCR name is eligible for display and tracking after two consecutive focused polls agree on the process, window and parsed name. At the default interval this adds roughly two seconds. A snapshot failure, loss of focus or a different candidate breaks agreement. An unchanged title strip can reuse its cached recognition after a fresh pixel digest check. Stable OCR mistakes remain possible. Native captions retain immediate detection and are still the only source of dimensions.

A docked hint expires 30 seconds after its last foreground observation. On the next poll the watcher stops attributing time to that hint. This also applies with background counting enabled. The watcher checks the native caption of a known floating window on each background poll and never runs background OCR. A missed switch between two polls remains undetectable.

Unreadable strips retry after 5, 10, 20, 40 and then 60 seconds. A changed strip returns to the ordinary five-second launch limit. No desktop pixels are saved. The existing visibility and draggable-title checks are unchanged.

### Local identity and history

The local display name is matched against the command-line override and TOML mappings first. This lets a person keep one total across Save As, choose different totals for identical names on separate runs and intentionally track a default-named canvas. Built-in default names and user patterns otherwise remain excluded unless unsaved tracking is enabled. When enabled, a detected visit gets a random ID that survives pauses on the same identified canvas. Changing windows, closing a canvas or losing confirmation can begin a new visit.

`-private-history` replaces the local project key with an HMAC-SHA256 pseudonym using a 32-byte random key in the local profile. The database retains a short pseudonymous label, timestamps and durations. Stored dimensions and automatically detected Discord names are suppressed for new private sessions. An explicit public alias, Discord dimensions and total visibility have separate controls. The key and the database are sensitive together. This mode is not database encryption. Config mappings and shell arguments can contain display names. Earlier records remain unchanged.

`-history list` shows closed sessions without starting Discord or the watcher. Move and delete operations require selected session numbers. A preview generates a confirmation code from the selected rows and destination. The apply command checks them again inside a transaction, recalculates totals from the remaining sessions and removes empty projects. Changed selections, duplicate or unavailable IDs, stale confirmation codes and partially failing writes cannot apply. Close the watcher before editing. Old copies and backups are unaffected.

### Storage recovery

SQLite waits briefly for an active writer. A busy, locked or full database pauses history while Discord continues. The watcher retries on polls after 2, 4, 8, 16 and then 30 seconds. It preserves the last confirmed duration until the original session can be finalized. It opens a fresh period for the current project after recovery. Time while paused is excluded. Shutdown attempts one final save. If storage remains unavailable, the last committed checkpoint is the recovery boundary. Non-retryable failures still require troubleshooting and restart.

## Automated verification

| Area | Result |
|---|---|
| Canvas detection | Synthetic caption fixtures covered five writing systems, multiple title heights, ambiguous OCR dimensions, a transient wrong name, changed process, background expiry and reentry. |
| Windows OCR | In-memory fixtures rendered a light title on dark at 24 px and a dark title on light at 36 px. Both yielded Probe with dimensions omitted. One full helper invocation per fixture took about 529 and 386 ms respectively. |
| OCR cost | A separate Windows Runtime timing in an already started PowerShell process measured five recognition calls per similar synthetic fixture. Engine-only calls took 31–58 ms. The bitmaps and timing boundaries differed. This does not establish the performance of a shipped native Go integration. A replacement would need the same focus, timeout and privacy checks. |
| Local project identity | Tests exercised a rename, identical names assigned to different IDs, case-insensitive overrides, localized patterns and reuse of an unsaved name on a later visit. |
| Privacy | Tests inspected temporary database and sidecar bytes for a sample title, checked key persistence and corruption, masked old names in the CLI and verified a private document name was absent from the isolated Windows IPC payload. |
| Editing | Tests validated split, merge, deletion, fractional totals, confirmation mismatch, preview without mutation, rollback on a mid-delete failure and refusal to edit open sessions. |
| Recovery | A separate SQLite writer held a lock across a switch and Paint exit. After release the old and new projects had exactly four and two seconds. A temporary page limit simulated a full database without filling a real drive. |
| Distribution | All Go tests, vet, both CGO-disabled builds, the configured portable ZIP, executable hash comparison, the new SHA-256 sidecar and a fresh-profile private run with an absent process and Discord disabled passed. |

Repeat the synthetic tests from the repository root. The optional benchmark invokes Windows OCR on generated text in memory.

```powershell
go test -count=1 ./...
go vet ./...
go test -run TestOCRBackoff -bench BenchmarkSyntheticOCR -benchtime=1x ./internal/document
```

## Still unverified

Real tablet input across drivers, Windows accessibility metadata on new Paint versions, physically suspending Windows, cross-account status visibility, actual sign-in and long-running memory use remain on the [release checklist](phase-5-release.md#verification-matrix). The checksum file accompanies the local ZIP. Signing and publishing were outside this change. The [Phase 6A preview](phase-6a-tray.md) documents the subsequent tray work.
