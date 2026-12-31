# Testing and what is left to do

To build the app and the command, see [Build it yourself](build.md).

## Testing

```sh
scripts/test.sh                # all checks that change no network settings, side by side
scripts/test.sh go shell       # only some: go, vet, e2e, shell, android
scripts/test-tunnel-linux.sh   # whole-computer mode, in disposable Linux containers
```

The first needs Go. ShellCheck, the Android SDK and PowerShell 7 (`pwsh`) are used if they
are there: without `pwsh`, the tests of the Windows network code and of Ctrl-C in
`tether.ps1` are skipped. The second script needs docker, podman or Apple's `container` as well.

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
| `docs/` | everything that is not needed to use it |
| `schemas/`, `testdata/qr/` | the pairing format, and samples that both sides test against |

The product name is in one place per platform: `android/app/src/main/res/values/strings.xml`
and `desktop/internal/brand/brand.go`.

## What was tested

On 30 and 31 December 2026, on a Mac with Apple silicon:

| What | How | Result |
|---|---|---|
| Go code | 90 unit tests with race detection; `go vet` for all three systems. The Windows network code runs in PowerShell 7 on macOS, against stand-ins for the Windows cmdlets | pass |
| Android app | 59 unit tests for the proxy, address rules, network choice, the screens, the password setting and QR codes; lint with warnings as errors; debug build | pass |
| Pairing text | each side reads what the other one writes, and both refuse the same broken texts; QR scanned from a screenshot | pass |
| The app | Android 15 **emulator**: every screen over the phone's hotspot and over a joined Wi-Fi, with and without a password; connecting, disconnecting and coming back; the hotspot turned on and off; dark theme, and the largest text on a small screen. An earlier version also: another network with the same address, many quick taps on start and stop | pass |
| Traffic through the app | HTTP, HTTPS and DNS over UDP to real sites; without a login over a hotspot and a joined Wi-Fi; with **Require a password** on, a wrong and a missing login and private addresses refused | pass |
| `--mode local` | on macOS, through the app on the emulator, and against a stand-in for the phone: Ctrl-C, engine crash, hard kill, wrong password, phone gone, sharing restarted with another login setting | pass |
| `--mode tunnel` | in **Linux containers**, against a stand-in for the phone: DNS, UDP, IPv6 blocked, no packet around the phone when it disappears, finding the phone at the gateway with nothing typed, settings identical after Ctrl-C, a closed output pipe, engine crash and hard kill. An earlier version also through the app on the emulator, with and without systemd-resolved | pass |
| `tether.ps1` | PSScriptAnalyzer and a run with PowerShell 7 **on macOS**, with Ctrl-C after piped input | pass |
| A real phone | see below | works |

**The real phone.** One Android phone with its own hotspot, and a Mac with `--mode
local`, twice.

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
| `tunnel-experimental` | macOS, Windows Server 2025 | `--mode tunnel` on the computer itself: pages and name lookups through the stand-in, settings identical after Ctrl-C, a closed output pipe, engine crash and hard kill. On Windows also that a lookup around the phone is blocked |
| `tunnel-linux` | Ubuntu | `scripts/test-tunnel-linux.sh` |
| `scripts`, `shellcheck` | Windows, Ubuntu | `tether.ps1` and the shell scripts, without running them |
| `android` | Ubuntu | unit tests, lint and debug build |

On Windows the stand-in phone asks for names over HTTPS. It runs on the same computer, where
sing-box blocks lookups outside the tunnel for every other program. A real phone is not affected.

In the emulator tests a cable took the place of Wi-Fi. Of 1,200 requests in whole-computer
mode through the app, two hung until they timed out. The cause is not known; 800 requests
through the app alone all worked.

**Not tested:**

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
- these steps of the README: installing the app from the download page, the Chrome commands
  for Linux and Windows, and everything else for Windows
- building the app in Android Studio, and `sudo ./tether.sh connect` and `restore` on macOS
- `restore --forget`, the PowerShell form of the [build commands](build.md), and
  [restoring the network by hand](troubleshooting.md#restoring-the-network-by-hand)

### Checks to do on real devices

1. Phone on mobile data, Wi-Fi off, its own hotspot on: follow the README with
   `--mode local` and open a few sites. Does `connect` find the phone with nothing to
   type? Does the first test page load now?
2. With the hotspot and Wi-Fi off, open the app and tap **Open hotspot settings**. Does it
   open the right page? Does the app go on by itself when you come back with it on?
3. Screen off for 30 minutes during a download: does it continue?
4. On a Mac, note `networksetup -getdnsservers Wi-Fi` and
   `networksetup -getinfo Wi-Fi`. Run `sudo ./tether.sh connect`, open sites, press
   Ctrl-C. Both must show the same as before.
5. Again, but end it with `sudo pkill -9 tether-utility` and then
   `sudo ./tether.sh restore`.
6. While connected, stop sharing on the phone: nothing may load until you press Ctrl-C,
   and `./tether.sh status` must say that the phone does not answer.
7. Steps 4 to 6 on Windows 11, with `Get-DnsClientServerAddress` and
   `Get-NetAdapterBinding -ComponentID ms_tcpip6`, and killing it in Task Manager. Then
   step 4 once more with `--qr` and the pairing text from a pipe, in Windows PowerShell 5.1
   and in PowerShell 7.
8. While connected, open a DNS leak test page: it may show only resolvers reached
   through the phone.

## Not done yet

- Signed releases and app stores: the app is a debug build.
- `desktop/cmd/tether-utility-gui/`: the start of a desktop window. It cannot connect.
  `desktop/internal/helper`, `wrapper` and `settings` belong to it, and so do most files
  in `schemas/`.
- `android/unfinished/phone-to-phone/`: using a sharing phone from another phone. Not
  part of the app.
- `ios/`: a sketch for using a sharing phone from an iPhone. Never built.
- IPv6 through the tunnel, and a limit on data or devices.
