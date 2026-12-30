# AGENT_TODO — the build checklist (start here)

You are the agent completing this project. Read, in order:
`../TetherLink_Utility_DeepDive_and_Build_Plan.md` §1–§2 (what the product
does and the carrier-bypass mechanism), §6 (the contracts: SOCKS5, TUN/DNS per
OS, leaks, privilege split, netguard, discovery), §8 (decisions, layout,
phases) and the Appendix of whichever file you are about to touch.

Then work top to bottom through this file. Every item has an **exit check**
you can run. Do not move a box from `[ ]` to `[x]` without running it.

Toolchain notes from the sandbox this was written in:
- Go was **not** preinstalled. `python3` + `urllib` can fetch
  `https://go.dev/dl/go1.27.5.linux-amd64.tar.gz` and unpack to `/opt/go`
  (there is no curl/wget).
- No Kotlin / Swift / PowerShell compilers were available — those files are
  unverified by a compiler.

---

## Phase 0 — Feasibility spike (2–4 days)  `[ ]`

- [ ] Android: make `android/app/src/main/java/com/example/tlu/socks/Socks5Server.kt`
      + `share/ShareService.kt` run as a real app (Compose screen with one
      button is enough). Needed: `build.gradle.kts`, a launcher icon, a
      notification channel, runtime permission request for `NEARBY_WIFI_DEVICES`
      (33+) / `ACCESS_FINE_LOCATION` (≤32).
      *Exit:* the phone starts a LocalOnlyHotspot in ≤ 30 s; a laptop joins it;
      `nc -v <phone> 1080` connects and gets a `05 00` greeting (use
      `go run ./cmd/tlucli probe`).
- [ ] Desktop: `go run ./cmd/tlucli config -mode tunnel -host <phone> -port 1080 > /tmp/sb.json`
      then run the pinned sing-box `run -c /tmp/sb.json` as root.
      *Exit:* `curl -4 https://ifconfig.me` via the TUN shows the phone's IP
      with the phone's Wi-Fi OFF; `dig example.com` resolves (remote DNS);
      disabling the phone's hotspot makes traffic stop with **no fallback** to
      the laptop's own internet.
- [ ] Record what broke (hotspot start latency per OEM, sing-box version
      differences, `sing-box format -c` acceptance of the generated JSON).
      *Exit:* notes appended to the plan's §8.5 Phase 0 line or a new
      `research/templates/notes/phase0.md`.

## Phase 1 — Desktop CLI, no GUI  `[ ]`

- [ ] `internal/engine`: process supervisor — `Start(ctx, cfg []byte, logSink func(string))`,
      wait for first "started" log line, `Stop()` with SIGTERM → 3 s → SIGKILL,
      exit-code surfacing. Keep `Build()` as is (tests lock its fields).
      Files: new `internal/engine/run.go`; TODOs referenced by `cmd/tlu-desktop/app.go`.
      *Exit:* `go test ./internal/engine -run Run` with a fake binary.
- [ ] `internal/helper`: server side (listen on the Unix socket with
      `SO_PEERCRED` UID check against `--allow-uid`), plus a client
      (`Dial()`, request/response by `ID`, `output`/`traffic` pushes).
      Files: new `internal/helper/server.go`, `client.go`; protocol is fixed in
      `protocol.go` (tests cover the codec).
      *Exit:* helper serves `status` and `start` to a client in the same UID;
      a different UID gets `denied`; frame > 1 MiB is refused.
- [ ] `internal/netguard`: `Apply(runner, st)` and `Restore(runner, st)` that
      actually *run* the `ApplyCommands`/`RestoreCommands` lists, verify the
      result (resolvectl status / `networksetup -getdnsservers` /
      `Get-DnsClientServerAddress`) and only then `Store.Clear()`. Linux first.
      *Exit:* kill -9 the helper mid-session → next `tlucli restore` (or
      `scripts/restore-network-linux.sh`) returns DNS to the DHCP value;
      `getent hosts example.com` works.
- [ ] `internal/sysproxy`: a `Runner` (exec) + snapshot before apply.
      *Exit:* GNOME: `gsettings get org.gnome.system.proxy mode` → `'manual'`
      while open, `'none'` after close; a crash + restore returns the previous
      value (not just `none`).
- [ ] `cmd/tlucli`: add `connect -host -port -mode tunnel|system|local` that
      drives the whole cycle (probe → build → apply netguard → run → verify →
      Ctrl-C → restore). Add `restore-network`.
      *Exit:* the §6.6 leak checklist in the plan passes on Ubuntu 22.04 + one
      Fedora; `tlucli connect` returns the shell prompt in a clean state.

## Phase 2 — Android MVP  `[ ]`

- [ ] Fill `Socks5Server.kt` TODOs: UDP ASSOCIATE, per-IP device limit
      (reply `0x02`), 300 s idle timeout, source-IP set for the device counter.
      *Exit:* two clients from different IPs work; a third beyond `devices=2` is
      refused with REP 0x02; `curl --socks5-hostname` to a UDP-only service
      still works via TCP fallback.
- [ ] `ShareService.kt`: the "use the system hotspot" path, hotspot-restart
      callback, notification with device count, `StateFlow` consumed by Compose.
      *Exit:* screen off 30 min → still sharing; rotation doesn't kill the
      service (it isn't an Activity).
- [ ] `ConnectVpnService.kt`: JNI `hev-socks5-tunnel` (`writeTunnelConfig` is
      already there), `setUnderlyingNetworks(wifiNetwork)` from `WifiJoiner`.
      *Exit:* a device joined by QR reaches the internet only through the
      phone; disabling the phone's data breaks the tunnel (no leak via mobile
      data of the joining phone — the VpnService catches it).
- [ ] `QrPayload.kt` + ZXing encoder + CameraX/ML Kit scanner screen.
      *Exit:* QR generated by the phone decodes with the desktop
      `go run ./cmd/tlucli qr -decode '<text>'` and vice versa (the spec sample
      in `schemas/qr-payload.v1.json` is the fixture).
- [ ] Free/Pro limit: count distinct client IPs; reject over-limit; UI shows
      the count. `[ ]`
- [ ] Manifest review against §5.6: `vpn` + `connectedDevice` FGS types are
      declared and passed to `startForeground` on API 34+ (both files already
      do this — verify on a real Android 14 device). `[ ]`

## Phase 3 — Desktop GUI (Wails)  `[ ]`

- [ ] `go get github.com/wailsapp/wails/v2@latest`; build
      `go build -tags wails ./cmd/tlu-desktop` (needs `libwebkit2gtk-4.1-dev` on
      Linux). Fix whatever the `app.go` skeleton missed — it has never been
      compiled.
      *Exit:* window opens, `Init()` returns the map with `canSystemProxy`.
- [ ] Copy `research/extracted_index.html` + `extracted_app.js` into
      `cmd/tlu-desktop/frontend/` (the `//go:embed all:frontend` expects it).
      Keep the vendor's ids (`#main #stateText #error #quotaWarn #output ...`)
      or re-map them in your own page; the binding table is
      `schemas/wails-bindings.md`.
      *Exit:* the button goes closed → opening → open and the page shows the
      "Open for mm:ss" timer from `session.since`.
- [ ] Implement `OpenTunnel`/`CloseTunnel` for real (replace the placeholder
      `Fail(ErrEngineFailed)`): call `engine.Run`, helper start/stop, netguard,
      emit `state` after each transition. `[ ]`
- [ ] `tray` + `keepRunning`; `systemnotify`; `update`/`promo` fetches behind
      the existing events. `[ ]`
      *Exit:* closing the window with keepRunning keeps the tunnel; the tray
      Quit path restores the network.

## Phase 4 — iOS (needs a Mac + Xcode + entitlements)  `[ ]`

- [ ] Xcode project: Runner app + PacketTunnel extension; entitlements from
      `ios/Runner/Runner.entitlements` and `ios/PacketTunnel/PacketTunnel.entitlements`.
- [ ] Add `hev-socks5-tunnel.xcframework` (`./build-apple.sh`), call
      `hev_socks5_tunnel_main_from_str` from `PacketTunnelProvider.startEngine`.
      *Exit:* tunnel up; DNS through it; screen-off limitation documented in the
      UI (join only works in foreground — plan §5.7).
- [ ] `HotspotConnector.join/leave` wired to the QR screen; manual SSID entry
      fallback. `[ ]`

## Phase 5 — Windows tunnel mode  `[ ]`

- [ ] `internal/netguard/netguard_windows.go`: PowerShell runner + the
      scheduled task (see `scripts/tlu-win-setup.ps1`), adapter GUID in state.
- [ ] `internal/sysproxy` Windows: WinINet registry + `InternetSetOption`.
- [ ] Wintun for sing-box: ship `wintun.dll` next to the binary (check the
      sing-box release notes for the exact file/version).
      *Exit:* Windows 11: tunnel up, `curl https://ifconfig.me` shows the phone
      IP; after killing the process, reboot → DNS/IPv6 restored by the task.

## Phase 6 — packaging & CI  `[ ]`

- [ ] `goreleaser` (or plain `go build` matrix) for linux/amd64, darwin
      universal, windows/amd64; embed/pin the sing-box binary per platform with
      a SHA256 (the vendor's `win.cmd` pins its version — see Appendix D).
- [ ] GitHub Actions: `gofmt -l .`, `go vet ./...`, `go test ./...`,
      `go build -tags wails` (Linux with GTK dev packages), plus the Android
      Gradle build, plus `sing-box format -c` over the three rendered configs
      (the matrix in §8.6).
- [ ] Update manifest (`latest.json` or the release API) + in-app update check.
      *Exit:* a tagged release produces 4 artifacts; the app's update event
      fires when a newer version exists.

## Phase 7 — hardening  `[ ]`

- [ ] Conformance tests for the phone-side server against
      `internal/socks5` (Go test binary can run against the phone over adb
      reverse). Cross-implementation: Go client ↔ Kotlin server ↔ sing-box
      outbound ↔ sing-box inbound.
- [ ] Fuzz `qrpayload.Parse` (`go test -fuzz`) and `helper.ReadFrame`; keep
      the 1 MiB and 1 KiB caps.
- [ ] IPv6 `socks.h` handling in `engine.Build` (currently would emit
      `"fd00::1/32"` — reject a non-IPv4 host for tunnel mode or normalise).
- [ ] Threat review against §8.9: token auth (RFC 1929) if you add it, rate
      limits, no open-proxy on the phone's mobile-data interface.

## Phase 8 — nice-to-haves  `[ ]`

- [ ] iPhone "show QR + pick Windows/Mac/Linux" flow; manual "Laptop setup"
      screen; promo card; "IP changed" toast; multi-language (es/pt/hi); the
      optional `phoneevent` feature (`schemas/event-frame.json` is the spec).

---

## File-by-file TODO index (what is in the code right now)

| File | TODO(agent) is… |
|---|---|
| `desktop/internal/engine/config.go` | process supervision lives elsewhere (see Phase 1); config itself is done. IPv6 host edge documented. |
| `desktop/internal/probe/probe.go` | — (complete; `osIsTimeout` could be `errors.As`). |
| `desktop/internal/socks5/client.go` | UDP ASSOCIATE, BIND → unsupported (it already errors), RFC 1929 auth. |
| `desktop/internal/discovery/discovery.go` | `GuessGateway` only on Linux (`/proc/net/route`); macOS/Windows stubs. |
| `desktop/internal/helper/protocol.go` | server/client + peer-UID auth (Phase 1). |
| `desktop/internal/netguard/*` | run + verify + snapshot original DNS list/resolv.conf bytes; Windows/PowerShell runner. |
| `desktop/internal/sysproxy/sysproxy.go` | Windows (WinINet); snapshot previous values before apply; KDE `kwriteconfig5` fallback. |
| `desktop/internal/qrpayload/qrpayload.go` | — (complete; keep in sync with `schemas/qr-payload.v1.json`). |
| `desktop/internal/settings/settings.go` | — |
| `desktop/internal/wrapper/state.go` | — (wire it to real open/close in `app.go`). |
| `desktop/cmd/tlu-desktop/app.go` | not compiled (Wails); `OpenTunnel`/`CloseTunnel` placeholder; RestoreNetwork/InstallTunnelService/OpenUpdate/OpenPromo/OpenTunnelServiceSettings empty. |
| `android/.../Socks5Server.kt` | UDP ASSOCIATE, auth, device limit, idle timeout, bind to hotspot iface, counters. |
| `android/.../ShareService.kt` | system-hotspot path, restart callback, StateFlow UI wiring. |
| `android/.../ConnectVpnService.kt` | JNI engine, `setUnderlyingNetworks`. |
| `android/.../WifiJoiner.kt` | suspend wrapper, wire network → VPN, release. |
| `android/.../QrPayload.kt` | encoder is here; the scanner screen itself is not. |
| `ios/PacketTunnel/PacketTunnelProvider.swift` | the engine call. |
| `ios/HotspotConnector.swift` | `currentSSID`, error mapping polish. |
| `scripts/*` | fold into Go (`tlu-desktop restore-network`), `--dry-run`, uninstall. |
| `schemas/*` | `event-frame.json` is spec only — no implementation yet. |
