# Building, testing and what is left to do

## Building and testing

```sh
scripts/test.sh                # all checks that change no network settings, side by side
scripts/test.sh go shell       # only some: go, vet, e2e, shell, android
scripts/test-tunnel-linux.sh   # whole-computer mode, in disposable Linux containers
scripts/test-android-emulator.sh   # one phone connected to another, on two emulators
```

The first needs Go; ShellCheck and the Android SDK are used if they are there. The
second needs docker, podman or Apple's `container` as well. The third needs the Android
SDK with the emulator and one system image, and about 4 GB of memory and disk. It makes
its own emulators and deletes them afterwards.

You can try the command without a phone. In `desktop/`:

```sh
go run ./e2e/testphone         # plays the phone on 127.0.0.1:1080 and prints its login
./tether.sh connect --mode local --host 127.0.0.1 --user test-user
```

| Folder | |
|---|---|
| `android/app/` | the app: `proxy/` (server), `share/` (hotspot, service), `connect/` (VPN to another phone), `pairing/` (QR), `ui/` |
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

A cable took the place of Wi-Fi between computer and emulator, so no real radio link
was involved. Of 1,200 requests in whole-computer mode through the app, two hung until
they timed out. The cause is not known; 800 requests through the app alone all worked.

**Not tested:**

- a real phone, real mobile data, and any Android version but 15
- whole-computer mode on a real Mac, and on a Linux desktop outside a container
- anything at all on Windows
- the GitHub Actions workflow in `.github/workflows/test.yml`. It includes the Windows
  checks and has not run yet.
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

## Not done yet

- App stores and ready-made downloads: you build the app yourself.
- `desktop/cmd/tether-utility-gui/`: the start of a desktop window. It cannot connect.
  `desktop/internal/helper`, `wrapper` and `settings` belong to it, and so do most files
  in `schemas/`.
- `ios/`: a sketch for using a sharing phone from an iPhone. Never built.
- IPv6 through the tunnel, and choosing the hotspot's name.
- Ads, payments and usage statistics: the app has none.
