# Testing and what is left to do

To build the app and the command, see [Build it yourself](build.md).

## Testing

```sh
scripts/test.sh                # all checks that change no network settings, side by side
scripts/test.sh go shell       # only some: go, vet, e2e, shell, android, ios
scripts/test-tunnel-linux.sh   # whole-computer mode, in disposable Linux containers
```

The first needs Go. ShellCheck, the Android SDK and PowerShell 7 (`pwsh`) are used if they
are there: without `pwsh`, the tests of the Windows network code and of Ctrl-C in
`tether.ps1` are skipped. `ios` needs a Mac with Xcode or its Command Line Tools and tests
the package, not the app. The second script needs docker, podman or Apple's `container` as well.

You can try the command without a phone. In `desktop/`:

```sh
go run ./e2e/testphone         # plays the phone on 127.0.0.1:1080; -login makes it want a login
./tether.sh connect --mode local --host 127.0.0.1
```

| Folder | |
|---|---|
| `android/app/` | the app: `proxy/` (server), `share/` (which network, service), `pairing/` (QR), `ui/` |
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

Open `ios/TetherUtility.xcodeproj` with Xcode 16 or newer. The steps are in
[Build it yourself](build.md#iphone-app). More detail:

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

On 30 and 31 December 2026, on a Mac with Apple silicon:

| What | How | Result |
|---|---|---|
| Go code | 94 unit tests with race detection; `go vet` for all three systems. The Windows network code runs in PowerShell 7 on macOS, against stand-ins for the Windows cmdlets | pass |
| Android app | 59 unit tests for the proxy, address rules, network choice, the screens, the password setting and QR codes; lint with warnings as errors; debug build | pass |
| Pairing text | each side reads what the other one writes, and both refuse the same broken texts; QR scanned from a screenshot | pass |
| The app | Android 15 **emulator**: every screen over the phone's hotspot and over a joined Wi-Fi, with and without a password; connecting, disconnecting and coming back; the hotspot turned on and off; dark theme, and the largest text on a small screen. An earlier version also: another network with the same address, many quick taps on start and stop | pass |
| Traffic through the app | HTTP, HTTPS and DNS over UDP to real sites; without a login over a hotspot and a joined Wi-Fi; with **Require a password** on, a wrong and a missing login and private addresses refused | pass |
| `--mode local` | on macOS, through the app on the emulator, and against a stand-in for the phone: Ctrl-C, engine crash, hard kill, wrong password, phone gone, sharing restarted with another login setting | pass |
| `--mode tunnel` | in **Linux containers**, against a stand-in for the phone: DNS, UDP, IPv6 blocked, no packet around the phone when it disappears, finding the phone at the gateway with nothing typed, a normal user typing the admin password in a terminal, settings identical after Ctrl-C, a closed output pipe, engine crash and hard kill. An earlier version also through the app on the emulator, with and without systemd-resolved | pass |
| `tether.ps1` | PSScriptAnalyzer and a run with PowerShell 7 **on macOS**, with Ctrl-C after piped input | pass |
| A real phone | see below | works |

The iPhone app, on 31 December 2026 on the same Mac:

| What | How | Result |
|---|---|---|
| Package | 86 tests: pairing against `testdata/qr`, address rules, which screen is shown when, finding the phone's port, the proxy server and the password setting, when devices come and go, with a login and without. Also with the thread sanitizer, except for one test about open files that cannot run under it | pass |
| Tunnel | 12 tests with the real engine, built for macOS, and hand-made packets: DNS, TCP, UDP, IPv6, phone gone and back, wrong interface, restarts, 256 connections (13 MB); with a login and without, against the stand-in for the phone and the app's own proxy | pass |
| Proxy server | on macOS, with the desktop command in `--mode local`, with a login and without: real HTTPS sites, 30 requests at once, a 10 MB download, private addresses refused | pass |
| App and extension | built by GitHub with Xcode 26.6, for the simulator and, unsigned, for an iPhone; the tunnel engine too | pass |
| Screens | the first screen of each tab in GitHub's simulator, in light, dark and with large text. The others drawn on the Mac with made-up states | three faults found and fixed |
| Finding the phone | the app's code for it reads the right router address from macOS | pass |

**The real phone.** One Android phone with its own hotspot, and a Mac with `--mode
local`, twice. The command loaded a test page then, which it no longer does.

With the screens as they are now and no login: the app saw that the hotspot was on, `connect`
found the phone at the gateway with nothing typed, and its test page loaded at the first try.
Requests were not counted or timed. Small fixes to how the app recognises a hotspot came after
this test.

With an earlier build, which always asked for a login: the login was accepted, sing-box
was downloaded, and 6 of 6 HTTPS requests worked. A separate Chrome window made all of its connections through the app; nobody
checked what the pages looked like. The command's own test page failed right after
connecting (error 502), and the cause is not known. Requests took 1.7 to 3.9 seconds
through the app, and 1.6 to 9.8 seconds over the same hotspot without it.

**On GitHub.** `.github/workflows/test.yml` runs for every change of a pull request, and all of
these must pass. The computers are GitHub's own, with a stand-in for the phone:

| Check | On | What it runs |
|---|---|---|
| `desktop` | Ubuntu, macOS, Windows Server 2025 | the Go tests, and `--mode local` with the real sing-box: pages, Ctrl-C, engine crash, hard kill, wrong password, phone gone. Pairing text through a pipe, on Windows with PowerShell 5.1 |
| `tunnel-experimental` | macOS, Windows Server 2025 | `--mode tunnel` on the computer itself, on macOS also through `tether.sh` and `sudo`: pages and name lookups through the stand-in, settings identical after Ctrl-C, a closed output pipe, engine crash and hard kill. On Windows also that a lookup around the phone is blocked |
| `tunnel-linux` | Ubuntu | `scripts/test-tunnel-linux.sh` |
| `scripts`, `shellcheck` | Windows, Ubuntu | `tether.ps1` and the shell scripts, without running them |
| `android` | Ubuntu | unit tests, lint and debug build |
| `ios` | macOS | the package with the real tunnel engine and with a real network like an iPhone's hotspot that comes and goes, and again in the iPhone simulator without it; the app and its extension, built for the simulator and, unsigned, for an iPhone; the app started in the simulator, with pictures of both tabs |

On Windows the stand-in phone asks for names over HTTPS. It runs on the same computer, where
sing-box blocks lookups outside the tunnel for every other program. A real phone is not affected.

In the emulator tests a cable took the place of Wi-Fi. Of 1,200 requests in whole-computer
mode through the app, two hung until they timed out. The cause is not known; 800 requests
through the app alone all worked.

**Not tested:**

- the iPhone app on an iPhone. It builds and starts in the simulator, which can do no more:
  finding the phone, scanning, joining the Wi-Fi, the VPN, blocking of traffic outside it,
  memory use in the extension, saving the password setting, and all of sharing are untried.
  So are signing it and VoiceOver
- on the real phone: the button that opens the hotspot settings, and sharing with
  **Require a password** on
- the app with TalkBack
- the app on a Wi-Fi that the phone joined without internet, such as a camera's
- on the real phone: whether it was on mobile data or on Wi-Fi during the test, its
  Android version, the screen being off, UDP, and whole-computer mode
- whole-computer mode on somebody's own Mac or Windows computer over Wi-Fi, and on a Linux
  desktop outside a container
- on macOS and Windows: that nothing goes around the phone when it disappears in
  whole-computer mode
- on Windows: Windows 10 and 11, ARM64, a real phone, Ctrl-C in `tether.ps1` after piped
  input, and network adapters with names like "以太网"
- these steps of the README: installing the app from the download page, the password prompt
  on somebody's own Mac, and everything for Windows, its admin prompt included
- building the app in Android Studio
- `restore --forget`, the PowerShell form of the [build commands](build.md), and
  [restoring the network by hand](troubleshooting.md#restoring-the-network-by-hand)

### Checks to do on real devices

1. Phone on mobile data, Wi-Fi off, its own hotspot on: follow the README and open a few
   sites and other apps. Does `connect` find the phone with only the admin password to type?
2. With the hotspot and Wi-Fi off, open the app and tap **Open hotspot settings**. Does it
   open the right page? Does the app go on by itself when you come back with it on?
3. Screen off for 30 minutes during a download: does it continue?
4. On a Mac, note `networksetup -getdnsservers Wi-Fi` and
   `networksetup -getinfo Wi-Fi`. Run `./tether.sh connect`, open sites, press
   Ctrl-C. Both must show the same as before.
5. Again, but end it with `sudo pkill -9 tether-utility` and then
   `./tether.sh restore`.
6. While connected, stop sharing on the phone: nothing may load until you press Ctrl-C,
   and `./tether.sh status` must say that the phone does not answer.
7. Steps 4 to 6 on Windows 11, with `Get-DnsClientServerAddress` and
   `Get-NetAdapterBinding -ComponentID ms_tcpip6`, and killing it in Task Manager. Then
   step 4 once more with `--qr` and the pairing text from a pipe, in Windows PowerShell 5.1
   and in PowerShell 7.
8. While connected, open a DNS leak test page: it may show only resolvers reached
   through the phone.

### Checks to do on a real iPhone

Do them on every iOS version you care about, and write down which.

1. Follow [Build it yourself](build.md#iphone-app) from the start. Does it build, install and open?
2. Android phone sharing with its own hotspot. Open the app before the iPhone has joined, then
   join in Settings and come back. Does the screen change by itself? Does **Connect** find the
   phone with nothing scanned or typed, ask for the VPN once and for no login, and say
   "Connected"? Do sites load, and does the Android phone say "Connected" as well? Then the same by
   scanning, with both phones on one Wi-Fi and the hotspot off. Last, scan the code in
   Android's own hotspot settings: does the iPhone join?
3. While connected, open a page that shows your IP address and one that tests for DNS and
   IPv6 leaks. Only the Android phone's carrier may appear.
4. Stop sharing on the Android phone. The app must say so within about a minute, or at once
   when you open it, and nothing
   may load, with mobile data on. Turn the hotspot off as well: still nothing. Disconnect:
   the iPhone is online again.
5. **Require a password** on in the Android app: does **Connect** ask for it, and does scanning
   need no typing? Then a wrong password, a wrong port, a Wi-Fi without a sharing phone,
   "Don't Join", "Don't Allow": does each give a message that helps?
6. Start the VPN from iOS's settings, after connecting and after sharing: it must refuse,
   and the app must say why.
7. Watch a video for 30 minutes with the screen off for some of it, and run a speed test. In Xcode,
   Debug → Attach to Process → TetherTunnel shows the memory. It should stay well under 50 MB.
8. In Xcode, stop the TetherTunnel process while connected. Does traffic then use the
   iPhone's own connection? If so, "How it works" is right to warn of it.
9. Make and receive a call and an SMS while connected.
10. Sharing: turn on Personal Hotspot, start sharing, join with a computer, and connect with
   `./tether.sh connect`. Does the app go from "Sharing is on" to "Connected", and back about
   90 seconds after you disconnect? Does the computer
   find the iPhone with nothing to type? Repeat over USB. If it fails, note the iOS version
   and the address the computer got: newer versions may give it only IPv6 or 192.0.0.2.
11. Turn on **Require a password** under **Advanced**, close the app from the app switcher
    and open it again. Is the setting still on, with the same login? Does the computer now
    have to log in?
12. While sharing, try to reach the proxy from another device on a Wi-Fi the iPhone is on,
    and over mobile data. Neither may work.

## Not done yet

- Signed releases and app stores: the app is a debug build.
- `desktop/cmd/tether-utility-gui/`: the start of a desktop window. It cannot connect.
  `desktop/internal/helper`, `wrapper` and `settings` belong to it, and so do most files
  in `schemas/`.
- `android/unfinished/phone-to-phone/`: using a sharing phone from another phone. Not
  part of the app.
- iPhone app: proof that it works on a real iPhone. Ads, subscriptions, analytics,
  TestFlight and the App Store are not part of it.
- IPv6 through the tunnel, and a limit on data or devices.
