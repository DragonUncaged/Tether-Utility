# Testing and what is left to do

To build the app and the command, see [Build it yourself](build.md).

## Testing

| | |
|---|---|
| `scripts/test.sh` | All checks that change no network settings, side by side. |
| `scripts/test.sh go shell` | Only some of them: `go`, `vet`, `e2e`, `shell`, `readme`, `android`, `ios`. |
| `scripts/test-tunnel-linux.sh` | Whole-computer mode, in disposable Linux containers. |
| `scripts/test-android-emulator.sh` | One phone connected to another, and sharing without the app on the screen, on two emulators. |

The first needs Go and Python 3, and on Linux a C compiler. ShellCheck, the Android SDK and
PowerShell 7 (`pwsh`) are used if they are there: without `pwsh`, the tests of the Windows
network code and of Ctrl-C in `tether.ps1` are skipped. With the Android SDK, `android` also needs
what [the app's build](build.md#without-android-studio) needs, the NDK included. `ios` needs
a Mac with Xcode or its Command Line Tools and tests the package, not the app. The second
script needs docker, podman or Apple's `container` as well. The third needs the Android SDK
with the NDK, the emulator and one system image, about 4 GB of memory and 8 GB of free disk.
The two emulators write only about 3 GB, but each one refuses to start with less than 7.4 GB
free. The script makes its own emulators, waits until they have mobile data and the
connecting one a working Wi-Fi, and deletes them afterwards. Now and then a new Android 15
emulator is without one of the two. Then the script turns airplane mode on and off, or joins
the Wi-Fi again, and says so.

On Windows, `go test ./...` in the `desktop` folder runs the Go tests.

On a Mac, this builds the downloads and uses the one for the Mac as the README says:

```sh
scripts/package.sh && scripts/check-readme.py --run dist
```

You can try the command without a phone. In `desktop/`, this plays the phone on `127.0.0.1:1080` until Ctrl-C. With
`-login` after it, it wants a login:

```sh
go run ./e2e/testphone
```

Then connect to it from a second terminal, also in `desktop/`:

```sh
./tether.sh connect --mode local --host 127.0.0.1
```

| Folder | |
|---|---|
| `android/app/` | the app: `proxy/` (server), `share/` (which network, service), `connect/` (VPN to another phone), `pairing/` (QR), `ui/` |
| `android/app/src/main/jni/`, `android/buildSrc/` | the engine for `connect/`: its connection to the app, and how it is downloaded, checked and compiled |
| `desktop/tether.sh`, `tether.ps1` | find or build the command and start it |
| `desktop/cmd/tether-utility/` | the command |
| `desktop/internal/` | `engine` (sing-box), `netguard` (save and restore settings), `socks5`, `qrpayload`, … |
| `desktop/e2e/` | end-to-end tests: the command with the real engine, and the app on emulators |
| `ios/TetherKit/` | Swift package: pairing, proxy server, tunnel engine control. Its tests run on a Mac |
| `ios/App/`, `ios/Tunnel/` | the iPhone app and its VPN extension |
| `ios/Config/` | bundle ID, team, permissions |
| `ios/engine/` | builds hev-socks5-tunnel from source, with one patch |
| `scripts/` | tests, and `package.sh`, which [makes the downloads](build.md#make-a-release) of the command |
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
- **Signing** needs a team and a bundle ID. The steps write yours to
  `ios/Config/Signing.local.xcconfig`, which wins over the defaults in `Signing.xcconfig` next to it. The
  extension (`….tunnel`) and the App Group (`group.…`) follow from it. With automatic signing Xcode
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

On 30 and 31 December 2026 and 1 January 2027, on a Mac with Apple silicon:

| What | How | Result |
|---|---|---|
| Go code | 98 unit tests with race detection; `go vet` for all three systems. The Windows network code runs in PowerShell 7 on macOS, against stand-ins for the Windows cmdlets | pass |
| Android app | 104 unit tests for the proxy, when sharing may come back, when devices come and go, the device limit, the password setting, address rules, network choice, when the app looks at its networks, the screens, what the user types, the VPN engine's settings and QR codes; lint with warnings as errors; debug and release build | pass |
| Pairing text | each side reads what the other one writes, and both refuse the same broken texts; QR scanned from a screenshot | pass |
| The app | Android 15 **emulator**: every screen over the phone's hotspot, with and without a password; connecting, disconnecting and coming back; the hotspot turned on and off; dark theme, and the largest text on a small screen. An earlier version also: another network with the same address, many quick taps on start and stop | pass |
| The choice **iPhone** | version 0.1.1 (10) on an Android 15 **emulator**: the text, both links open the browser, a phone whose only browser is switched off shows a message and the app goes on, a login, the dark theme, and the largest text on a small screen. This is about the screen only | pass |
| Traffic through the app | HTTP, HTTPS and DNS over UDP to real sites; without a login over a hotspot; with **Require a password** on, a wrong and a missing login and private addresses refused; with a limit of one device, a second one refused while the first goes on | pass |
| Phone to phone | two linked Android 15 **emulators**: Android's own hotspot on one, joined by the other, which finds the phone with nothing typed or scanned. HTTP, HTTPS, DNS over UDP; losing the hotspot and joining it again; sharing stopped; **Require a password** on, with the QR code read by the camera. With the app in the background: the hotspot turned off, which ends sharing. All of this before the app stopped sharing over a joined Wi-Fi. Since then, on 31 December 2026: with Wi-Fi on and the hotspot off, the app asks for the hotspot and offers no way to share; and sharing ends when a Wi-Fi takes the hotspot's place. The whole test again on 1 January 2027 with version 0.1.1 (10), and with the signed, shrunk file of version 0.1.2 (11) | pass |
| Sharing in the background | the signed, shrunk file of version 0.1.2 (11) on an Android 15 **emulator**. The button in the quick settings: on, off, hotspot off, locked phone, before the first start in the app, and with a device limit that was typed just before. The app killed while it shares: it comes back at the same address and port, with the same limit. It stays off after a stop in the app, with the button or with Android's own **Stop**, after the hotspot went off, and after 3 returns in an hour. The question about battery saving comes once | pass |
| The return, repeated | version 0.1.2 (11) on an Android 15 **emulator**, not left out of battery saving, killed 1 to 12 seconds after leaving the app: 8 starts in the app, and 8 with the button first and then in the app. It came back 16 of 16 times, after 2 to 11 seconds. Two other runs of `TestAndroidBackground` failed at this point: once Android refused it ("startForeground() not allowed"), and once there was no system log, so the reason is not known. Killing the process stands in for Android ending the app by itself | pass, with 2 misses before |
| The text about battery saving on Android 8 to 11 | checked against Android's source for 8.0, 10 and 11, not on a device with Android 8 to 11 | read only |
| The update | version 0.1.2 (11), signed and shrunk, installed over 0.1.1 (10) on an Android 15 **emulator**: the login, the device limit and the chosen device are still there. The licences and both links for the iPhone open | pass |
| The VPN | Android 15 **emulator**, against a stand-in for the phone at the gateway: VPN refused, no phone there, no Wi-Fi, the phone on another port, a typed address, a phone with and without a login, wrong password, a password full of special characters, HTTP, HTTPS, DNS. No packet around the VPN except from Android and the system apps it exempts (see below), IPv6 included, also with mobile data on and the other phone or the Wi-Fi gone. Ending it from the app, the notification and Android's settings; "Block connections without VPN" with the app killed. The whole test again on 1 January 2027 with the signed, shrunk file of version 0.1.2 (11). An earlier version, with a typed address and always a login, also on Android 8.0 | pass |
| The app at rest | Android 15 **emulator**, sharing in the background with no device connected, for 45 seconds: its threads ran 5 times, all of them Android's own housekeeping. Before the app waited for events it was 571 times. A device that has gone leaves the count after 90 seconds, in the background too. Version 0.1.2 (11), shrunk, in three rounds of 45 seconds: 1 or 2 times, and about 35 MB of memory | pass |
| Release build | shrunk, signed with a debug key, version 0.1.2 (11): **Phone to phone**, **Sharing in the background**, **The update** and **The VPN** above, all on Android 15 | pass |
| `--mode local` | on macOS, through the app on the emulator, and against a stand-in for the phone: Ctrl-C, engine crash, hard kill, wrong password, phone gone, sharing restarted with another login setting | pass |
| `--mode tunnel` | in **Linux containers**, against a stand-in for the phone: DNS, UDP, IPv6 blocked, no packet around the phone when it disappears, finding the phone at the gateway with nothing typed, a normal user typing the admin password in a terminal, settings identical after Ctrl-C, a closed output pipe, engine crash and hard kill. An earlier version also through the app on the emulator, with and without systemd-resolved | pass |
| `tether.ps1` | PSScriptAnalyzer and a run with PowerShell 7 **on macOS**, with Ctrl-C after piped input. As it is in the download, without the source and in a folder with a space in its name, with PowerShell 7 **on Linux**: `status`, `help`, and the message when the program is missing | pass |
| The downloads | the README's commands, up to `connect`, with the packages from `scripts/package.sh` on this computer in place of the release: on this Mac, for Apple chips and for Intel, and in a clean Debian 13 container on ARM64. An earlier version also in Ubuntu 24.04. Without Go, in a folder with a space in its name, and in one that cannot be written to | pass |
| Installing Git and Go | the README's block for Linux, and then the build, in the Debian container. An earlier version of these commands also with `go test ./...`, and in the Ubuntu one. For the Mac only that Apple has notarized Go's installer; it was not run. The commands for Windows come from the websites of Git and winget | pass on Linux |
| A real phone | see below | works |

**Packets around the VPN.** In the emulator tests of the connecting phone, a recorder lists
every packet that leaves the phone. Any packet around the VPN fails the test, except
Android's own checks of its networks and TCP connections of the system apps that Android
lets around every VPN. The test asks the emulator which apps those are: the ones with the
permission `CONNECTIVITY_USE_RESTRICTED_NETWORKS`. Other apps cannot get it.

Google Play services is one of them, and it does that: on 31 December 2026, right after
the VPN had started, it opened a connection to 192.179.26.188, port 443, on the Wi-Fi. The
test did not exempt these apps then and failed. The shell has the permission too, but it is
not exempt, because the test looks for leaks as the shell.

The test prints every connection of these apps that it excuses, with address, user ID and
package name, and ends with their number, also if that is 0 or a step has failed. Android's own
checks are among them if the program behind them has the permission. In the last run there
were 3 with one phone and 1 with two.

The checks begin when the VPN takes over and leave no gaps between the steps. Before the
last two runs they only began when the app showed "Connected", about a second later, so the
earlier runs say nothing about that second.

**One packet is still unexplained.** On the same day another run failed with one line, just
after the phone had joined the hotspot again: a TCP packet to 142.251.150.119, port 443,
from user ID 0. It was seen this once.

- The recorder then started anew for each step. It shows user ID 0 for a connection that
  was opened before it started and that its program has closed since. The same kind of line
  came up again without the app connected, by making Android check whether its Wi-Fi is
  online. Everything that went to that line's address was opened by Android's network
  service, user ID 1073.
- The address is one of those of `www.google.com`, which that check asks on port 443.
- The app sets up the VPN once and keeps it until **Disconnect**. Its own connections go
  only to the sharing phone.

So Android's own check may have sent it, and so may Play services. Nobody recorded who did.
Now the recorder runs from before the VPN until the end of the test and notes who opens each
connection. Since then the packet has not come back in 8 complete runs of the test with one
phone and 7 of the test with two. In these runs another program also goes on using
connections from before the VPN and opens new ones all the time; none of its packets went
around the VPN.

The iPhone app, on 31 December 2026 on the same Mac:

| What | How | Result |
|---|---|---|
| Package | 94 tests: pairing against `testdata/qr`, address rules, which screen is shown when, finding the phone's port, the proxy server, the password setting and the device limit, when devices come and go, that it never shares over a Wi-Fi the iPhone has joined, with a login and without. An earlier version, with 86 tests, also with the thread sanitizer, except for one test about open files that cannot run under it | pass |
| Tunnel | 12 tests with the real engine, built for macOS, and hand-made packets: DNS, TCP, UDP, IPv6, phone gone and back, wrong interface, restarts, 256 connections (13 MB); with a login and without, against the stand-in for the phone and the app's own proxy | pass |
| Proxy server | on macOS, with the desktop command in `--mode local`, with a login and without: real HTTPS sites, 30 requests at once, a 10 MB download, private addresses refused | pass |
| App and extension | an earlier version built by GitHub with Xcode 26.6, for the simulator and, unsigned, for an iPhone; the tunnel engine too. This version only type-checked on a Mac, without `ScannerView`, `Hotspot` and `Keychain` and with stand-ins for what only iOS has | pass, not built |
| Screens | of an earlier version: the first screen of each tab in GitHub's simulator, in light, dark and with large text. The others drawn on the Mac with made-up states | three faults found and fixed |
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

**A whole computer on a real phone.** On 31 December 2026 one Mac used one Android phone's hotspot
with `./tether.sh connect`, from 17:44 to about 18:40. The app was an earlier build, from before it
shared over its own hotspot only. Sites loaded through the tunnel, sometimes slowly: of 9 small pages in a row, 5 took
0.9 to 3.3 seconds and 4 took longer than 4 seconds. The cause is not known. Ctrl-C put
the Mac's settings back: afterwards no DNS server set by hand was left on the Wi-Fi, IPv6 was back to
automatic, and the default route was the normal router. No engine process and no saved restore file
were left, `status` said "Not connected", and a site loaded in 0.1 seconds.

**On GitHub.** `.github/workflows/test.yml` runs for every change of a pull request, and all of
these must pass. The computers are GitHub's own, with a stand-in for the phone:

| Check | On | What it runs |
|---|---|---|
| `desktop` | Ubuntu, macOS, Windows Server 2025 | the Go tests, and `--mode local` with the real sing-box: pages, Ctrl-C, engine crash, hard kill, wrong password, phone gone. Pairing text through a pipe, on Windows with PowerShell 5.1 |
| `tunnel-experimental` | macOS, Windows Server 2025 | `--mode tunnel` on the computer itself, on macOS also through `tether.sh` and `sudo`: pages and name lookups through the stand-in, settings identical after Ctrl-C, a closed output pipe, engine crash and hard kill. On Windows also that a lookup around the phone is blocked |
| `tunnel-linux` | Ubuntu | `scripts/test-tunnel-linux.sh` |
| `packages`, `use-packages` | macOS, which builds them and tries its own for Apple chips, and for Intel through Rosetta; Ubuntu and Windows, on x64 and ARM64 | `scripts/package.sh`, then the README's commands up to `connect` with `scripts/check-readme.py`: no Go, on Windows no Git either and only the tools of Windows itself, `status` and `help`, a folder that cannot be written to. The README has one block for the Mac and for Linux and says what to write instead of `mac`; the check reads that from the README too. It uses `pipefail`, because the shell does not notice by itself when the download into `tar` fails. On macOS that no file is in quarantine, and on Windows that none has the mark of the web, which is what makes Gatekeeper and SmartScreen ask |
| `scripts`, `shellcheck` | Windows, Ubuntu | `tether.ps1` and the shell scripts, without running them |
| `android` | Ubuntu | unit tests, lint, debug build and unsigned release build, and that neither contains a path of the computer that built it |
| `ios` | macOS | the package with the real tunnel engine and with a real network like an iPhone's hotspot that comes and goes, and again in the iPhone simulator without it; the app and its extension, built for the simulator and, unsigned, for an iPhone; the app started in the simulator, with pictures of both tabs |

On Windows the stand-in phone asks for names over HTTPS. It runs on the same computer, where
sing-box blocks lookups outside the tunnel for every other program. A real phone is not affected.

In the emulator tests a cable took the place of Wi-Fi. Of 1,200 requests in whole-computer
mode through the app, two hung until they timed out. The cause is not known; 800 requests
through the app alone all worked.

**Not tested:**

- the app on a phone that is on Wi-Fi and has its hotspot on at the same time. An emulator cannot
  have both on
- the iPhone app as it is now, with the device limit, the licences, the version number, the choice of
  an Android phone and the Android app's wording: not built and not started anywhere yet
- the iPhone app on an iPhone. An earlier version builds and starts in the simulator, which can do no more:
  finding the phone, scanning, joining the Wi-Fi, the VPN, blocking of traffic outside it,
  memory use in the extension, saving the password setting, and all of sharing are untried.
  So are signing it and VoiceOver
- on the real phone: the button that opens the hotspot settings, and sharing with
  **Require a password** on
- the app with TalkBack
- the app on a Wi-Fi that the phone joined without internet, such as a camera's
- on the real phone: whether it was on mobile data or on Wi-Fi during the test, its
  Android version, the screen being off, and UDP
- the app as it is now on any real phone
- whole-computer mode on somebody's own Windows computer, and on a Linux desktop outside a
  container. On somebody's own Mac: what happens when the phone disappears
- on macOS and Windows: that nothing goes around the phone when it disappears in
  whole-computer mode
- on Windows: Windows 10 and 11, ARM64, a real phone, Ctrl-C in `tether.ps1` after piped
  input, and network adapters with names like "以太网"
- the button in the quick settings, and sharing that comes back, on any Android version but 15 and on a real phone. Phone
  makers may end apps in their own way
- why sharing did not come back within 30 seconds in 1 of 7 runs on the emulator, after a start in the app.
  Android may have refused it, but the cause was not found
- the app on any Android version but 15 since it waits for Android to report changes of the
  hotspot, and on phones whose maker may have changed that report
- phone to phone on real phones: camera, Wi-Fi, screen off, battery saving, and what phone
  makers change. Also any Android version but 8.0 and 15, a phone that connects over USB
  or Bluetooth, and a second phone that is refused because of the device limit
- a release signed with a key of your own, installed over an older one. Version 0.1.2 over 0.1.1 was, with the debug key of both
- on GitHub: the job `android-emulator` since the repairs in `scripts/test-android-emulator.sh`.
  `TestAndroidConnect` and `TestAndroidPhones` passed there before them, on the main branch on 31
  December 2026. `TestAndroidBackground` is newer than that. An earlier
  run failed: one emulator had no mobile data, another one no way out through its Wi-Fi. The two
  faults come and go, so a failure does not count yet; see the comment in the workflow.
- the downloads from the real release page. GitHub's check takes them from the
  computer itself
- that Gatekeeper and SmartScreen really stay silent on somebody's own computer. A runner has nobody to
  ask and may have them switched off, so the check only looks for the marks that make them ask. The same
  goes for virus scanners, for Smart App Control on Windows 11, and for company rules about unsigned programs
- the README's commands that install Git and Go on Windows and on a Mac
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
   and `./tether.sh status` must say that the phone does not answer, or that it cannot tell.
7. Steps 4 to 6 on Windows 11, with `Get-DnsClientServerAddress` and
   `Get-NetAdapterBinding -ComponentID ms_tcpip6`, and killing it in Task Manager. Then
   step 4 once more with `--qr` and the pairing text from a pipe, in Windows PowerShell 5.1
   and in PowerShell 7.
8. While connected, open a DNS leak test page: it may show only resolvers reached
   through the phone.
9. Two Android phones, one on mobile data: follow "Connect another Android phone" in the README.
   Does the app find the other phone?
10. Then tap **Stop sharing**. The other phone, with its own mobile data on, must say "No
    internet", and nothing may load until you tap **Disconnect**.
11. Connected, with the screens of both phones off for 30 minutes: is it still connected?

### Checks to do on a real iPhone

Do them on every iOS version you care about, and write down which.

1. Follow [Build it yourself](build.md#iphone-app) from the start. Does it build, install and open?
2. Android phone sharing with its own hotspot. Open the app before the iPhone has joined, then
   join in Settings and come back. Does the screen change by itself? Does **Connect** find the
   phone with nothing scanned or typed, ask for the VPN once and for no login, and say
   "Connected"? Do sites load, and does the Android phone say "Connected" as well? Then the same by
   scanning the code under **Connection details**. Last, scan the code in
   Android's own hotspot settings: does the iPhone join?
3. While connected, open a page that shows your IP address and one that tests for DNS and
   IPv6 leaks. Only the Android phone's carrier may appear.
4. Stop sharing on the Android phone. The app must say so within about a minute, or at once
   when you open it, and nothing
   may load, with mobile data on. Turn the hotspot off as well: still nothing. Disconnect:
   the iPhone is online again.
5. **Require a password** on in the Android app: does **Connect** ask for it, and does scanning
   need no typing? Then a wrong password, a wrong port, a Wi-Fi without a sharing phone,
   "Don't Join", "Don't Allow", and a limit of one device that is in use: does each give a message
   that helps?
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
    have to log in? The same with **Devices at the same time** set to 1 and two devices.
12. While sharing, try to reach the proxy from another device on a Wi-Fi the iPhone is on,
    and over mobile data. Neither may work.

## Not done yet

- App stores, and signed downloads: the app is signed with a debug key, and the programs for Mac and
  Windows are not signed.
- An installer, Homebrew or winget for the command.
- `desktop/cmd/tether-utility-gui/`: the start of a desktop window. It cannot connect.
  `desktop/internal/helper`, `wrapper` and `settings` belong to it, and so do most files
  in `schemas/`.
- iPhone app: proof that it works on a real iPhone. TestFlight and the App Store are not part of it.
- IPv6 through the tunnel.
- Ads, payments and usage statistics: the apps have none.
