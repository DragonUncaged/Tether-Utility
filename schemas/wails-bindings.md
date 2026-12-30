# Wails bindings — `window.go.main.App` (contract for the GUI)

Recovered from the vendor's frontend (`research/extracted_app.js`, i18n keys in
`research/extracted_app.js`). Your app does not have to match these names — but
if you want the vendor's page to work unmodified, bind exactly these. The Go
side of the contract is `desktop/cmd/tlu-desktop/app.go`; schemas referenced
here live in this folder.

## Methods (18)

| Method | Args | Returns | Notes |
|---|---|---|---|
| `Init` | — | `{platform, canSystemProxy, version, servers[], language, mode, session, keepRunning, analytics}` | Called once at boot. `session` is the same shape as `Status()`. |
| `Status` | — | `Session` = `{state, mode, host, port, lost, stopped, since, errorCode}` | Polled every 1 s while open (and once after open/close). |
| `OpenTunnel` | `host: string, port: number, mode: "tunnel"\|"system"\|"local"` | `error \| null` | Errors are `error.<code>` strings (see `errors.json`). |
| `CloseTunnel` | — | `error \| null` | Begins `closing`; the `state` event follows. |
| `ScanNetwork` | — | `error \| null` | Background sweep; results arrive as the `phones` event. |
| `CancelScan` | — | — | Stops a sweep in flight. |
| `SaveSettings` | `mode: string, lang: string` | `error \| null` | Also re-renders the page language. |
| `SetUILanguage` | `lang: string` | `error \| null` | |
| `SetKeepRunning` | `on: boolean` | `error \| null` | Tray behaviour. |
| `SetAnalytics` | `on: boolean` | `error \| null` | Opt-in. |
| `RemoveServer` | `host: string, port: number` | `error \| null` | Removes from the saved list (max 10). |
| `RestoreNetwork` | `prompt: boolean` | `error \| null` | Runs `netguard` restore via the helper; used by the "restore" banner. |
| `OpenUpdate` | `lang: string` | — | Opens the release download page. |
| `OpenURL` | `url: string` | — | https only. |
| `OpenPromo` | `id: string, lang: string` | — | Records the click, opens the promo URL. |
| `TunnelServiceStatus` | — | `{supported, installed, running, detail}` | Polled every 3 s while the service card is visible. |
| `InstallTunnelService` | `prompt: boolean` | `error \| null` | Installs the privileged helper. |
| `OpenTunnelServiceSettings` | — | — | Opens the OS page where the helper can be inspected. |

## Events (6)

| Event | Payload | When |
|---|---|---|
| `state` | `Session` | After every state transition (open/close/fail/lost/stopped). |
| `output` | `{line: string}` | One sing-box log line (UI keeps 300; `/error\|fatal\|panic\|fail/i` lines render red). |
| `phones` | `{host, port, latency}` or `{error: "not_found"}` | End of a scan (or each hit, if you stream them). |
| `update` | `{version, url}` or null | When an update check finds a newer release. |
| `updateCheck` | `{checkedAt}` | Optional tick so the UI can show "checked just now". |
| `promos` | `[{id, title, url, image?}]` | Promo cards refresh. |

## Timing constants (from the vendor's JS)

- `OUTPUT_LINES = 300` — log ring buffer size.
- `ERROR_LINE = /error|fatal|panic|fail/i` — lines that get the error colour.
- `SERVICE_POLL_MS = 3000` — `TunnelServiceStatus` poll interval.
- `TOAST_MS = 4000` — toast lifetime.
- Status poll: 1000 ms while the tunnel is open, stopped when closed.
- `quota.warning` is shown after closing an open tunnel (nudge, not a block).

## State machine (must match `internal/wrapper`)

```
closed --BeginOpen--> opening --Opened--> open --BeginClose--> closing --Closed--> closed
   ^                      |                  |  \--Lost (phone silent)        |
   +------ Fail(code) ----+------------------+---------------------------------+
```

`lost` and `stopped` are sub-flags of `open`, not states: the tunnel is still
held (no traffic falls back to the local network — it just stops).
