# `research/templates/` — starter code for the build (for the next agent)

These are **scaffolds**: the architecture, the hard-won facts and the test
harness are written; the TODOs are the work left. They match
`../../TetherLink_Utility_DeepDive_and_Build_Plan.md` §3.4 (module map), §8.2
(component specs), §8.4 (schemas) and Appendices A–D (facts recovered from the
vendor's binary and scripts).

```
research/templates/
├── AGENT_TODO.md              ← the checklist: what to do, in what order, with acceptance criteria
├── desktop/                   ← Go module `example.com/tlu-desktop` — COMPILES + TESTS PASS today
│   ├── cmd/tlucli/            the headless CLI (Phase 1 tool): probe · config · scan · qr
│   ├── cmd/tlu-desktop/       Wails GUI adapter behind `-tags wails` (+ a stub main without the tag)
│   └── internal/
│       ├── engine/            sing-box config .Build(Options): 3 templates, JSON-validated
│       ├── probe/             the SOCKS5 greeting probe (discovery + health check)
│       ├── socks5/            minimal SOCKS5 client (CONNECT, IPv4/domain/IPv6, remote DNS)
│       ├── socks5test/        fake SOCKS5 server for tests (ok / refuse / auth / silent / garbage)
│       ├── discovery/         candidate IPs + concurrent sweep, gateway guess from /proc/net/route
│       ├── wrapper/           session state machine (closed → opening → open → closing)
│       ├── helper/            framed protocol (4-byte length + JSON) for the privileged helper
│       ├── netguard/          restore-state store + per-OS command builders
│       ├── sysproxy/          GNOME/KDE/macOS command builders (+ Windows TODO) & detection
│       ├── qrpayload/         QR v1 encode/parse with host:port and WIFI: fallbacks
│       └── settings/          JSON settings store (last 10 servers, atomic writes)
├── android/                   Kotlin skeletons: ShareService, Socks5Server, ConnectVpnService, WifiJoiner, QrPayload, Manifest, build.gradle.kts
├── ios/                       Swift skeletons: PacketTunnelProvider, HotspotConnector, entitlements, Info.plist
├── scripts/                   install-tunnel-service.sh · restore-network-linux.sh · tlu-mac-restore.sh · tlu-win-setup.ps1
└── schemas/                   qr-payload.v1.json · settings.schema.json · errors.json · event-frame.json · wails-bindings.md
```

## What is verified here, exactly

Run from `research/templates/desktop/` (any Go ≥ 1.22; this sandbox used
`go1.27.5` unpacked to `/opt/go`):

```bash
gofmt -l .            # prints nothing
go vet ./...          # clean
go build ./...        # builds (cmd/tlu-desktop without -tags wails is a stub that explains itself)
go test ./...         # 10 packages, 57 test functions, all pass
go run ./cmd/tlucli config -mode tunnel -host 192.168.43.1 -port 1080
go run ./cmd/tlucli qr -host 192.168.43.1 -port 1080 -ssid TLU-AB12CD -pass s3cr3t
```

Nothing else in this folder has been compiled: there was no Kotlin, Swift or
PowerShell toolchain in the sandbox. Treat those files as reviewed-by-eye
templates; the first thing to do on a real machine is get each one building.

## What the Go code already proves (the useful part)

- **The sing-box configs are right** (`internal/engine/config.go`): the three
  modes from Appendix C — Linux/macOS tunnel (`auto_route`+`strict_route`,
  `gvisor` stack, DNS `remote` over the phone, AAAA/HTTPS emptied,
  `PHONE_IP/32 → direct`), Windows tunnel (`fakeip`, `dns.msftncsi.com`
  predefine, half routes `0.0.0.0/1` + `128.0.0.0/1`), and the local `mixed`
  inbound. `Build` validates the IP literal, the ports, and that the rendered
  output is valid JSON. Tests assert the leak-relevant fields by name.
- **The SOCKS5 contract is executable** (`internal/socks5`, `internal/probe`,
  `internal/socks5test`): greeting `05 01 00` → expect `05 00`; CONNECT with
  domain ATYP so DNS resolves on the phone; `ReplyError{Code}` for non-zero
  REP; timeouts honoured; context cancellation honoured (set deadline in the
  past to wake a blocked read).
- **Discovery is deterministic** (`internal/discovery`): gateway first, the
  /24 of each interface's own address (a /16 never becomes 65k probes),
  network/broadcast skipped, self skipped, dedupe, cap, 64-way concurrent,
  first hit wins and cancels the rest.
- **The state machine the UI renders** is in `internal/wrapper` with all 13
  error codes; `lost`/`stopped` are sub-flags of `open`, never a fallback.
- **The restart safety net** is a design in `internal/netguard`: state saved
  atomically *before* any change, second save refused (`ErrPending`), cleared
  only after a verified restore; per-OS command lists mirror the vendor's
  public scripts (resolvectl / resolv.conf+sysctl / networksetup / PowerShell).

## Conventions

- **`TODO(agent):`** marks work left. `grep -rn "TODO(agent)" .` lists it all.
  Every TODO says *what* and usually *why*; none should be deleted without
  doing the work.
- **Error codes are the UI contract** (`schemas/errors.json`). Go returns a
  code; the page renders `i18n["error." + code]`. Do not invent new codes
  without adding them to that file and to both languages.
- **The GUI is behind `-tags wails`** so `go build ./...` never needs the Wails
  module. When you wire it up: `go get github.com/wailsapp/wails/v2@latest`,
  build with `-tags wails`, and copy `research/extracted_index.html` +
  `research/extracted_app.js` into `cmd/tlu-desktop/frontend/` as the starting
  page (the embed path is `all:frontend`).
- **Schemas before code**: if you change a wire format, change
  `schemas/*.json` first — `internal/qrpayload` and `android/.../QrPayload.kt`
  must stay byte-compatible (there is a spec sample in both plus in the JSON
  Schema example).

## The short path from here (details in `AGENT_TODO.md`)

1. **Phase 0 spike**: on Android, run `Socks5Server.kt` inside
   `ShareService.kt`; from the desktop run
   `go run ./cmd/tlucli probe -host <phone> -port 1080` then
   `go run ./cmd/tlucli config -mode tunnel -host <phone> -port 1080 > sb.json`
   and `sing-box run -c sb.json` (config is already proven valid JSON).
2. **Phase 1 CLI**: fill `engine.Run/supervisor`, privilege helper, netguard
   apply+restore, `tlucli connect`; acceptance = the §6.6 leak checklist.
3. **Phase 2 Android MVP**: the five Kotlin files, plus the Compose UI, QR,
   device limit, `vpn`/`connectedDevice` FGS types.
4. **Phases 3–8** as in the plan (§8.5); `AGENT_TODO.md` maps every remaining
   TODO to a phase and a file.

## Provenance / caution

The Go packages were written from the facts in the plan; where the plan says
[INFERRED] the code says so too. Two known rough edges are documented in the
code rather than hidden: an IPv6 `socks.h` host produces `"<host>/32"` in the
`ip_cidr` rule (IPv4-only in the template — reject or convert), and the Wails
adapter has not been compiled (no Wails deps here). Both are marked.
