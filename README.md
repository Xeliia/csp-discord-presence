# CSP Presence

A small Windows companion for Clip Studio Paint. While Paint runs, Discord Rich Presence shows **In Clip Studio Paint**. Closing Paint clears the activity. The companion stays open to watch for the next launch and retries automatically if Discord closes.

Phase 1 uses only process detection. It sends no artwork, filenames or paths. Document names, drawing and idle states, project timers, TOML settings and automatic startup are planned.

## Run on Windows

Use Windows 10/11, Discord desktop and Go 1.26 or newer to build from source. In the [Discord Developer Portal](https://discord.com/developers/applications), create or select an application named **Clip Studio Paint** and copy its Application ID. No public key, bot token or asset upload is needed for this text-only activity.

From PowerShell in the repository root, replace the placeholder with the numeric ID.

```powershell
$env:CSP_DISCORD_APP_ID = "<APPLICATION_ID>"
go build -o bin/csp-presence.exe ./cmd/csp-presence
.\bin\csp-presence.exe
```

Leave the console running. Start Paint itself, since the Clip Studio hub alone does not trigger presence. Stop the companion with **Ctrl+C** to clear the activity. A second launch exits without changing the first instance.

- To try it briefly, run `.\bin\csp-presence.exe -duration 16s` with Paint already open.
- To override the ID for one run, use `-discord-app-id "<APPLICATION_ID>"`.
- To make a local executable that also works by double-clicking, build with the environment variable above set.

```powershell
go build -ldflags "-X main.defaultAppID=$env:CSP_DISCORD_APP_ID" -o bin/csp-presence.exe ./cmd/csp-presence
```

The flag takes priority over the environment variable, then the built-in ID. Building with a default ID embeds it in the executable. The repository does not include a default ID.

## Development

```powershell
go test ./...
go vet ./...

# Inspect local window captions without publishing a Discord activity
go run ./cmd/csp-probe -once -discord-app-id=
```

The diagnostic probe prints window captions that can contain private names. The companion does not inspect captions. See the [project docs](.docs/README.md), [Phase 0 findings](.docs/phase-0-feasibility.md) and [Phase 1 verification guide](.docs/phase-1-presence.md).
