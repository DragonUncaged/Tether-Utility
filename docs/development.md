# Building, testing and what is left to do

## Building the app without Android Studio

You need JDK 17, `adb`, and the Android SDK with platform 36, build tools 35.0.0 and NDK
28.2.13676358. The build downloads what is missing if you have accepted the SDK licences;
the NDK alone is about 1 GB. The path of the folder must not have a space in it. In the
`android` folder, on macOS and Linux:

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
scripts/test.sh go shell       # only some: go, vet, e2e, shell, android
scripts/test-tunnel-linux.sh   # whole-computer mode, in disposable Linux containers
scripts/test-android-emulator.sh   # one phone connected to another, on two emulators
```

The first needs Go. ShellCheck, the Android SDK and PowerShell 7 (`pwsh`) are used if they
are there: without `pwsh`, the tests of the Windows network code and of Ctrl-C in
`tether.ps1` are skipped. The second script needs docker, podman or Apple's `container` as
well. The third needs the Android SDK with the emulator and one system image, and about
4 GB of memory and disk. It makes its own emulators and deletes them afterwards.

You can try the command without a phone. In `desktop/`:

```sh
go run ./e2e/testphone         # plays the phone on 127.0.0.1:1080; -login makes it want a login
./tether.sh connect --mode local --host 127.0.0.1
```

| Folder | |
|---|---|
| `android/app/` | the app: `proxy/` (server), `share/` (which network, service), `connect/` (VPN to another phone), `pairing/` (QR), `ui/` |
| `android/app/src/main/jni/`, `android/buildSrc/` | the engine for `connect/`: its connection to the app, and how it is downloaded, checked and compiled |
| `desktop/tether.sh`, `tether.ps1` | find or build the command and start it |
| `desktop/cmd/tether-utility/` | the command |
| `desktop/internal/` | `engine` (sing-box), `netguard` (save and restore settings), `socks5`, `qrpayload`, … |
| `desktop/e2e/` | end-to-end tests with the real engine |
| `docs/` | everything that is not needed to use it |
| `schemas/`, `testdata/qr/` | the pairing format, and samples that both sides test against |

The product name is in one place per platform: `android/app/src/main/res/values/strings.xml`
and `desktop/internal/brand/brand.go`.

## A signed release

`./gradlew assembleRelease` in `android/` makes a smaller build without debugging. Without
a key it is `app-release-unsigned.apk`, which no phone accepts. The key is yours: nothing
in this repository creates one or contains one.

1. Once, make a key and keep it safe. Android only accepts updates signed with the same
   one, and nobody can replace it for you.

   ```sh
   keytool -genkeypair -v -keystore ~/tether-release.jks -alias tether -keyalg RSA -keysize 4096 -validity 10000
   ```

2. Say where it is, in environment variables or as the same four lines in
   `android/keystore.properties`, which git ignores:

   ```properties
   TETHER_KEYSTORE=/path/to/tether-release.jks
   TETHER_KEYSTORE_PASSWORD=...
   TETHER_KEY_ALIAS=tether
   TETHER_KEY_PASSWORD=...
   ```

3. In `android/`, run `./gradlew assembleRelease`. The result is
   `app/build/outputs/apk/release/app-release.apk`. Raise `versionCode` in
   `app/build.gradle.kts` for every release.

A phone with a debug build has to remove that first, because its key is another one.

## What was tested

On 30 and 31 December 2026, on a Mac with Apple silicon:

| What | How | Result |
|---|---|---|
| Go code | 90 unit tests with race detection; `go vet` for all three systems. The Windows network code runs in PowerShell 7 on macOS, against stand-ins for the Windows cmdlets | pass |
| Android app | 89 unit tests for the proxy, limits, the password setting, address rules, network choice, the screens, what the user types, the VPN engine's settings and QR codes; lint with warnings as errors; debug and release build | pass |
| Pairing text | each side reads what the other one writes, and both refuse the same broken texts; QR scanned from a screenshot | pass |
| The app | Android 15 **emulator**: every screen over the phone's hotspot and over a joined Wi-Fi, with and without a password; connecting, disconnecting and coming back; the hotspot turned on and off; dark theme, and the largest text on a small screen. An earlier version also: another network with the same address, many quick taps on start and stop | pass |
| Traffic through the app | HTTP, HTTPS and DNS over UDP to real sites; without a login over a hotspot and a joined Wi-Fi; with **Require a password** on, a wrong and a missing login and private addresses refused | pass |
| Phone to phone | two linked Android 15 **emulators**: Android's own hotspot on one, joined by the other, which finds the phone with nothing typed or scanned. HTTP, HTTPS, DNS over UDP; losing the hotspot and joining it again; a data limit that ends sharing; **Require a password** on, with the QR code read by the camera | pass |
| The VPN | Android 15 **emulator**, against a stand-in for the phone at the gateway: VPN refused, no phone there, no Wi-Fi, the phone on another port, a typed address, a phone with and without a login, wrong password, a password full of special characters, HTTP, HTTPS, DNS. No app's packet around the VPN, IPv6 included, also with mobile data on and the other phone or the Wi-Fi gone. Ending it from the app, the notification and Android's settings; "Block connections without VPN" with the app killed. An earlier version, with a typed address and always a login, also on Android 8.0 | pass |
| Release build | shrunk, signed with a debug key: both tests above on Android 15 | pass |
| `--mode local` | on macOS, through the app on the emulator, and against a stand-in for the phone: Ctrl-C, engine crash, hard kill, wrong password, phone gone, sharing restarted with another login setting | pass |
| `--mode tunnel` | in **Linux containers**, against a stand-in for the phone: DNS, UDP, IPv6 blocked, no packet around the phone when it disappears, finding the phone at the gateway with nothing typed, settings identical after Ctrl-C, a closed output pipe, engine crash and hard kill. An earlier version also through the app on the emulator, with and without systemd-resolved | pass |
| `tether.ps1` | PSScriptAnalyzer and a run with PowerShell 7 **on macOS**, with Ctrl-C after piped input | pass |
| A real phone | see below | works, with one open point |

**The real phone.** One Android phone with its own hotspot, and a Mac with `--mode
local`. The login was accepted, sing-box was downloaded, and 6 of 6 HTTPS requests
worked. A separate Chrome window made all of its connections through the app; nobody
checked what the pages looked like. The command's own test page failed right after
connecting (error 502), and the cause is not known. Requests took 1.7 to 3.9 seconds
through the app, and 1.6 to 9.8 seconds over the same hotspot without it. This was an
earlier build, which always asked for a login and had other screens.

In the emulator tests a cable took the place of Wi-Fi. Of 1,200 requests in whole-computer
mode through the app, two hung until they timed out. The cause is not known; 800 requests
through the app alone all worked.

**Not tested:**

- on the real phone: the screens as they are now, the button that opens the hotspot
  settings, sharing without a login and `connect` finding the phone by itself
- the app with TalkBack
- on the real phone: whether it was on mobile data or on Wi-Fi during the test, its
  Android version, the screen being off, UDP, and whole-computer mode
- whole-computer mode on a real Mac, and on a Linux desktop outside a container
- anything at all on Windows. That includes Ctrl-C after piped input, Windows PowerShell 5.1,
  and network adapters with names like "以太网"
- phone to phone on real phones: camera, Wi-Fi, screen off, battery saving, and what phone
  makers change. Also any Android version but 8.0 and 15, a phone that connects over USB
  or Bluetooth, and one device more than the limit (unit tests only)
- joining the Wi-Fi of a code that has one with Android's own dialog: only an earlier version
  was tested. The app does not make such codes for Android's own hotspot
- a release signed with a key of your own, installed over an older one
- the GitHub Actions workflow in `.github/workflows/test.yml`. It includes the Windows
  checks and the Android emulators, and has not run yet. A failure of the emulators does
  not count so far; see the comment there.
- these steps of the README: installing the app from the download page, building it in
  Android Studio, the Chrome commands for Linux and Windows, everything else for Windows,
  and `sudo ./tether.sh connect` and `restore` on macOS
- `restore --forget`, the PowerShell form of the build commands above, and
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
9. Two Android phones, one on mobile data: follow "Connect another Android phone" in the README.
   Does the app find the other phone?
10. Then tap **Stop sharing**. The other phone, with its own mobile data on, must say "No
    internet", and nothing may load until you tap **Disconnect**.
11. Connected, with the screens of both phones off for 30 minutes: is it still connected?

## Not done yet

- App stores, and signed downloads: the app to download is a debug build.
- `desktop/cmd/tether-utility-gui/`: the start of a desktop window. It cannot connect.
  `desktop/internal/helper`, `wrapper` and `settings` belong to it, and so do most files
  in `schemas/`.
- `ios/`: a sketch for using a sharing phone from an iPhone. Never built.
- IPv6 through the tunnel, and choosing the hotspot's name.
- Ads, payments and usage statistics: the app has none.
