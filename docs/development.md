# Building, testing and what is left to do

## Building and testing

```sh
scripts/test.sh                # all checks that change no network settings, side by side
scripts/test.sh go shell       # only some: go, vet, e2e, shell, android, ios
scripts/test-tunnel-linux.sh   # whole-computer mode, in disposable Linux containers
```

The first needs Go; ShellCheck and the Android SDK are used if they are there. `ios` needs
a Mac with Xcode or its Command Line Tools and tests the package, not the app. The
second needs docker, podman or Apple's `container` as well.

You can try the command without a phone. In `desktop/`:

```sh
go run ./e2e/testphone         # plays the phone on 127.0.0.1:1080 and prints its login
./tether.sh connect --mode local --host 127.0.0.1 --user test-user
```

| Folder | |
|---|---|
| `android/app/` | the app: `proxy/` (server), `share/` (hotspot, service), `pairing/` (QR), `ui/` |
| `desktop/tether.sh`, `tether.ps1` | find or build the command and start it |
| `desktop/cmd/tether-utility/` | the command |
| `desktop/internal/` | `engine` (sing-box), `netguard` (save and restore settings), `socks5`, `qrpayload`, … |
| `desktop/e2e/` | end-to-end tests with the real engine |
| `ios/TetherKit/` | Swift package: pairing, proxy server, tunnel engine control. Its tests run on a Mac |
| `ios/App/`, `ios/Tunnel/` | the iPhone app and its VPN extension |
| `ios/Config/` | bundle ID, team, permissions |
| `ios/engine/` | builds hev-socks5-tunnel from source, with one patch |
| `docs/` | everything that is not needed to use it |
| `schemas/`, `testdata/qr/` | the pairing format, and samples that all sides test against |

The product name is in one place per platform: `android/app/src/main/res/values/strings.xml`
and `desktop/internal/brand/brand.go`. On iOS it is in the texts and in both `Info.plist` files.

### The iPhone app

Open `ios/TetherUtility.xcodeproj` with Xcode 16 or newer. The steps are in the
[README](../README.md#build-it-yourself). More detail:

- **Membership.** The app needs the capabilities Network Extensions, Hotspot and App
  Groups. Apple gives the first two only to paid members of the Apple Developer Program or
  the Enterprise Program
  ([list](https://developer.apple.com/help/account/reference/supported-capabilities-ios/)).
  An individual membership is enough to run it on your own iPhone. For the App Store, VPN
  apps must come from an organization (App Review Guideline 5.4).
- **Signing** is set in `ios/Config/Signing.xcconfig` only: team and bundle ID. The
  extension (`….tunnel`) and the App Group (`group.…`) follow from it. Values you do not
  want in git go into `Signing.local.xcconfig` next to it. With automatic signing Xcode
  registers the IDs and capabilities itself. If you do it by hand, both IDs need Network
  Extensions and the App Group, and the app's needs Hotspot as well.
- **The engine** is built by a build phase, the first time and when something about it
  changes. The source is kept in `~/Library/Caches/tether-utility`. The patch makes its
  connections use the Wi-Fi interface only; on Apple systems the engine has no such
  setting. It gets packets through a pair of sockets, because iOS has no supported way to
  get at the tunnel's own file descriptor.
- **The simulator** shows the app but cannot run a VPN extension or join a hotspot.
- Apple's reference for blocking traffic outside the tunnel is
  [Routing your VPN network traffic](https://developer.apple.com/documentation/networkextension/routing-your-vpn-network-traffic).

## What was tested

On 30 December 2026, on a Mac with Apple silicon:

| What | How | Result |
|---|---|---|
| Go code | 79 unit tests with race detection; `go vet` for all three systems | pass |
| Android app | 37 unit tests for the proxy, address rules, network choice and QR codes; lint with warnings as errors; debug build | pass |
| Pairing text | each side reads what the other one writes, and both refuse the same broken texts; QR scanned from a screenshot | pass |
| The app | Android 15 **emulator**: both ways of sharing, denied permission, hotspot failing and dying, Wi-Fi lost, stop, restart with a new password, many quick taps on start and stop | pass |
| Traffic through the app | HTTP, HTTPS and DNS over UDP to real sites; wrong and missing password and private addresses refused | pass |
| `--mode local` | on macOS, through the app on the emulator, and against a stand-in for the phone: Ctrl-C, engine crash, hard kill, wrong password | pass |
| `--mode tunnel` | in **Linux containers**, through the app on the emulator, and against a stand-in: DNS, UDP, IPv6 blocked, no packet around the phone when it disappears, settings identical after Ctrl-C, a closed output pipe, engine crash and hard kill, with and without systemd-resolved | pass |
| `tether.ps1` | PSScriptAnalyzer and a run with PowerShell 7 **on macOS** | pass |

On 31 December 2026, on the same Mac:

| What | How | Result |
|---|---|---|
| iPhone app: package | 47 tests: pairing against `testdata/qr`, address rules, proxy server; also with the thread sanitizer | pass |
| iPhone app: tunnel | 12 tests with the real engine, built for macOS, and hand-made packets: DNS, TCP, UDP, IPv6, phone gone and back, wrong interface, restarts, 256 connections (13 MB); against the stand-in for the phone and the app's own proxy | pass |
| iPhone app: proxy server | on macOS, with the desktop command in `--mode local`: real HTTPS sites, 30 requests at once, a 10 MB download, private addresses refused | pass |
| iPhone app: app and extension | type-checked against the Mac Catalyst parts of the macOS 26.5 SDK; project file read by `plutil` and the `xcodeproj` library | no errors |

A cable took the place of Wi-Fi between computer and emulator, so no real radio link
was involved. Of 1,200 requests in whole-computer mode through the app, two hung until
they timed out. The cause is not known; 800 requests through the app alone all worked.

**Not tested:**

- the iPhone app as a whole. It has never been built with Xcode, started, or run on an
  iPhone or in a simulator. That includes scanning, joining the Wi-Fi, the VPN, blocking
  of traffic outside it, memory use in the extension, and all of sharing.
- the tunnel engine built for iOS
- a real phone, real mobile data, and any Android version but 15
- whole-computer mode on a real Mac, and on a Linux desktop outside a container
- anything at all on Windows
- the GitHub Actions workflow in `.github/workflows/test.yml`. It includes the Windows
  checks and the iPhone build, and has not run yet.
- these commands: everything for Windows in the README; `sudo ./tether.sh connect`
  and `restore` on macOS; `restore --forget`; and
  [restoring the network by hand](troubleshooting.md#restoring-the-network-by-hand)

### Checks to do on real devices

1. Phone on mobile data, Wi-Fi off: **Create a hotspot**, join it with a computer, and
   open a few sites with `--mode local`.
2. The same with the phone's own hotspot and the second option.
3. Screen off for 30 minutes during a download: does it continue?
4. On a Mac, note `networksetup -getdnsservers Wi-Fi` and
   `networksetup -getinfo Wi-Fi`. Run `sudo ./tether.sh connect`, open sites, press
   Ctrl-C. Both must show the same as before.
5. Again, but end it with `sudo pkill -9 tether-utility` and then
   `sudo ./tether.sh restore`.
6. While connected, stop sharing on the phone: nothing may load until you press Ctrl-C.
7. Steps 4 to 6 on Windows 11, with `Get-DnsClientServerAddress` and
   `Get-NetAdapterBinding -ComponentID ms_tcpip6`, and killing it in Task Manager.
8. While connected, open a DNS leak test page: it may show only resolvers reached
   through the phone.

### Checks to do on a real iPhone

Do them on every iOS version you care about, and write down which.

1. Follow the README from the start. Does it build, install and open?
2. Android phone sharing with its own hotspot, iPhone on mobile data: scan the code. Does
   the iPhone join, ask for the VPN once, and say "Connected"? Do sites load, and does
   "Data used" rise on both phones?
3. While connected, open a page that shows your IP address and one that tests for DNS and
   IPv6 leaks. Only the Android phone's carrier may appear.
4. Stop sharing on the Android phone. Within ten seconds the app must say so, and nothing
   may load, with mobile data on. Turn the hotspot off as well: still nothing. Disconnect:
   the iPhone is online again.
5. Wrong password, wrong port, not on the Wi-Fi, "Don't Join", "Don't Allow": does each
   give a message that helps?
6. Start the VPN from iOS's settings: it must refuse, and the app must say why.
7. Watch a video for 30 minutes with the screen off for some of it, and run a speed test. In Xcode,
   Debug → Attach to Process → TetherTunnel shows the memory. It should stay well under 50 MB.
8. In Xcode, stop the TetherTunnel process while connected. Does traffic then use the
   iPhone's own connection? If so, "How it works" is right to warn of it.
9. Make and receive a call and an SMS while connected.
10. Sharing: turn on Personal Hotspot, start sharing, join with a computer, and connect with
   `./tether.sh connect --mode local --host 172.20.10.1`. Does the app say "Sharing is on"?
   Does the computer reach the proxy? Repeat over USB. If it fails, note the iOS version
   and the address the computer got: newer versions may give it only IPv6 or 192.0.0.2.
11. While sharing, try to reach the proxy from another device on a Wi-Fi the iPhone is on,
    and over mobile data. Neither may work.

## Not done yet

- Signed releases and app stores: you get a debug build, made by yourself.
- `desktop/cmd/tether-utility-gui/`: the start of a desktop window. It cannot connect.
  `desktop/internal/helper`, `wrapper` and `settings` belong to it, and so do most files
  in `schemas/`.
- `android/unfinished/phone-to-phone/`: using a sharing phone from another phone. Not
  part of the app.
- iPhone app: proof that it works on a real iPhone. Ads, subscriptions, analytics,
  TestFlight and the App Store are not part of it.
- IPv6 through the tunnel, a limit on data or devices, and choosing the hotspot's name.
