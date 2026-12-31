# Building, testing and what is left to do

## Building the app without Android Studio

You need JDK 17, `adb`, and the Android SDK with platform 36 and build tools 35.0.0. In
the `android` folder, on macOS and Linux:

```sh
export ANDROID_HOME=/path/to/your/android/sdk
./gradlew assembleDebug
adb install -r app/build/outputs/apk/debug/app-debug.apk
```

In PowerShell, set the path with `$env:ANDROID_HOME = "C:\path\to\your\android\sdk"` and
write `.\gradlew.bat` for `./gradlew`.

## Testing

```sh
scripts/test.sh                # all checks that change no network settings, side by side
scripts/test.sh go shell       # only some: go, vet, e2e, shell, android, ios
scripts/test-tunnel-linux.sh   # whole-computer mode, in disposable Linux containers
```

The first needs Go. ShellCheck, the Android SDK and PowerShell 7 (`pwsh`) are used if they
are there: without `pwsh`, the tests of the Windows network code are skipped. `ios` needs
a Mac with Xcode or its Command Line Tools and tests the package, not the app. The second
script needs docker, podman or Apple's `container` as well.

You can try the command without a phone. In `desktop/`:

```sh
go run ./e2e/testphone         # plays the phone on 127.0.0.1:1080; -login makes it want a login
./tether.sh connect --mode local --host 127.0.0.1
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

On 30 and 31 December 2026, on a Mac with Apple silicon:

| What | How | Result |
|---|---|---|
| Go code | 89 unit tests with race detection; `go vet` for all three systems. The Windows network code runs in PowerShell 7 on macOS, against stand-ins for the Windows cmdlets | pass |
| Android app | 49 unit tests for the proxy, address rules, network choice, the password setting and QR codes; lint with warnings as errors; debug build | pass |
| Pairing text | each side reads what the other one writes, and both refuse the same broken texts; QR scanned from a screenshot | pass |
| The app | Android 15 **emulator**: both ways of sharing, denied permission, hotspot failing and dying, Wi-Fi lost, another network with the same address, stop, the password setting on and off and after an app restart, many quick taps on start and stop | pass |
| Traffic through the app | HTTP, HTTPS and DNS over UDP to real sites; without a login over a hotspot and a joined Wi-Fi; with **Require a password** on, a wrong and a missing login and private addresses refused | pass |
| `--mode local` | on macOS, through the app on the emulator, and against a stand-in for the phone: Ctrl-C, engine crash, hard kill, wrong password, phone gone, sharing restarted | pass |
| `--mode tunnel` | in **Linux containers**, against a stand-in for the phone: DNS, UDP, IPv6 blocked, no packet around the phone when it disappears, finding the phone at the gateway with nothing typed, settings identical after Ctrl-C, a closed output pipe, engine crash and hard kill. An earlier version also through the app on the emulator, with and without systemd-resolved | pass |
| `tether.ps1` | PSScriptAnalyzer and a run with PowerShell 7 **on macOS** | pass |
| A real phone | see below | works, with one open point |

The iPhone app, on 31 December 2026 on the same Mac:

| What | How | Result |
|---|---|---|
| Package | 59 tests: pairing against `testdata/qr`, address rules, the proxy server and the password setting, with a login and without; also with the thread sanitizer | pass |
| Tunnel | 12 tests with the real engine, built for macOS, and hand-made packets: DNS, TCP, UDP, IPv6, phone gone and back, wrong interface, restarts, 256 connections (13 MB); with a login and without, against the stand-in for the phone and the app's own proxy | pass |
| Proxy server | on macOS, with the desktop command in `--mode local`, with a login and without: real HTTPS sites, 30 requests at once, a 10 MB download, private addresses refused | pass |
| App and extension | type-checked against the Mac Catalyst parts of the macOS 26.5 SDK; project file read by `plutil` and the `xcodeproj` library | no errors |

**The real phone.** One Android phone, with its own hotspot and **Use my phone's hotspot or
current Wi-Fi**, and a Mac with `--mode local`. The login was accepted, sing-box was
downloaded, and 6 of 6 HTTPS requests worked. A separate Chrome window made all of its
connections through the app; nobody checked what the pages looked like. The command's own
test page failed right after connecting (error 502), and the cause is not known. Requests
took 1.7 to 3.9 seconds through the app, and 1.6 to 9.8 seconds over the same hotspot
without it. This was an earlier build, which always asked for a login.

In the emulator tests a cable took the place of Wi-Fi. Of 1,200 requests in whole-computer
mode through the app, two hung until they timed out. The cause is not known; 800 requests
through the app alone all worked.

**Not tested:**

- the iPhone app as a whole. It has never been built with Xcode, started, or run on an
  iPhone or in a simulator. That includes scanning, joining the Wi-Fi, the VPN, blocking
  of traffic outside it, memory use in the extension, saving the password setting, and all
  of sharing. The tunnel engine has not been built for iOS either.
- on the real phone: sharing without a login and `connect` finding the phone by itself
- on the real phone: whether it was on mobile data or on Wi-Fi during the test, its
  Android version, **Create a hotspot**, the screen being off, UDP, and whole-computer mode
- whole-computer mode on a real Mac, and on a Linux desktop outside a container
- anything at all on Windows
- the GitHub Actions workflow in `.github/workflows/test.yml`. It includes the Windows
  checks and the iPhone build, and has not run yet.
- these steps of the README: installing the app from the download page, building it in
  Android Studio, building the iPhone app, the Chrome commands for Linux and Windows,
  everything else for Windows, and `sudo ./tether.sh connect` and `restore` on macOS
- `restore --forget`, the PowerShell form of the build commands above, and
  [restoring the network by hand](troubleshooting.md#restoring-the-network-by-hand)

### Checks to do on real devices

1. Phone on mobile data, Wi-Fi off, its own hotspot on: follow the README with
   `--mode local` and open a few sites. Does `connect` find the phone with nothing to
   type? Does the first test page load now?
2. The same with **Create a hotspot** and the phone's own hotspot off.
3. Screen off for 30 minutes during a download: does it continue?
4. On a Mac, note `networksetup -getdnsservers Wi-Fi` and
   `networksetup -getinfo Wi-Fi`. Run `sudo ./tether.sh connect`, open sites, press
   Ctrl-C. Both must show the same as before.
5. Again, but end it with `sudo pkill -9 tether-utility` and then
   `sudo ./tether.sh restore`.
6. While connected, stop sharing on the phone: nothing may load until you press Ctrl-C,
   and `./tether.sh status` must say that the phone does not answer.
7. Steps 4 to 6 on Windows 11, with `Get-DnsClientServerAddress` and
   `Get-NetAdapterBinding -ComponentID ms_tcpip6`, and killing it in Task Manager.
8. While connected, open a DNS leak test page: it may show only resolvers reached
   through the phone.

### Checks to do on a real iPhone

Do them on every iOS version you care about, and write down which.

1. Follow the README from the start. Does it build, install and open?
2. Android phone sharing with its own hotspot, the iPhone joined to it: scan the code. Does
   the iPhone ask for the VPN once, for no login, and say "Connected"? Do sites load, and
   does "Data used" rise on both phones? Then with **Create a hotspot** and the iPhone on
   mobile data: does it join by itself?
3. While connected, open a page that shows your IP address and one that tests for DNS and
   IPv6 leaks. Only the Android phone's carrier may appear.
4. Stop sharing on the Android phone. Within ten seconds the app must say so, and nothing
   may load, with mobile data on. Turn the hotspot off as well: still nothing. Disconnect:
   the iPhone is online again.
5. **Require a password** on in the Android app: does scanning still need no typing? Then
   type the details: wrong password, no password, wrong port, not on the Wi-Fi, "Don't
   Join", "Don't Allow": does each give a message that helps?
6. Start the VPN from iOS's settings, after connecting and after sharing: it must refuse,
   and the app must say why.
7. Watch a video for 30 minutes with the screen off for some of it, and run a speed test. In Xcode,
   Debug → Attach to Process → TetherTunnel shows the memory. It should stay well under 50 MB.
8. In Xcode, stop the TetherTunnel process while connected. Does traffic then use the
   iPhone's own connection? If so, "How it works" is right to warn of it.
9. Make and receive a call and an SMS while connected.
10. Sharing: turn on Personal Hotspot, start sharing, join with a computer, and connect with
   `./tether.sh connect --mode local`. Does the app say "Sharing is on"? Does the computer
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
- IPv6 through the tunnel, a limit on data or devices, and choosing the hotspot's name.
