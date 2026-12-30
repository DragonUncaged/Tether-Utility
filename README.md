# Tether Utility

Use your Android phone's internet connection on a computer.

- **On the phone**, an app opens a Wi-Fi hotspot (or uses a network you already
  have) and shares its connection through a password-protected proxy.
- **On the computer**, one command sends either everything or only the apps you
  choose through that proxy.

> **Status: works in tests, not yet tried on a real phone with mobile data, nor
> with a real Mac or Windows PC in whole-computer mode.** See
> [What was tested](#what-was-tested) before you rely on it.

## How it works

```
 computer                                     phone                     internet
┌──────────────────────────┐  Wi-Fi   ┌──────────────────────┐
│ your apps → sing-box ────┼─────────▶│ Tether Utility app   │──▶ mobile data
│ (started by tether.sh /  │  SOCKS5, │ (username + password)│    or whatever the
│  tether.ps1)             │  login   │                      │    phone is using
└──────────────────────────┘          └──────────────────────┘
```

The app is a SOCKS5 proxy. It makes the connections itself, so websites and the
network see connections made by an app on the phone. The command on the computer
runs [sing-box](https://sing-box.sagernet.org/), a separate open-source program,
to bring your computer's traffic to the proxy.

There are two ways to connect:

| | `--mode tunnel` (default) | `--mode local` |
|---|---|---|
| What uses the phone | the whole computer | only apps you point at a proxy port |
| Admin rights | needed | not needed |
| Changes to the computer | DNS, IPv6 and routes, put back afterwards | none |
| When the phone disappears | traffic stops; it does not fall back to another connection | those apps have no connection |

## What is supported

| | |
|---|---|
| Phone | Android 8.0 or newer. An iPhone cannot share this way; `ios/` is an unfinished sketch of the receiving side. |
| macOS | Apple silicon and Intel |
| Linux | x86-64 and ARM64, with or without systemd-resolved |
| Windows | 10 and 11, x64 and ARM64 |
| Traffic | TCP and UDP over IPv4, and names resolved through the phone. In whole-computer mode IPv6 is switched off, and `ping` does not work. |

There are no ready-made downloads yet, so you build both parts yourself. That
takes one command each.

## 1. The phone

You need [Android Studio](https://developer.android.com/studio), or JDK 17 and the
Android SDK (platform 36, build tools 35.0.0).

```sh
cd android
export ANDROID_HOME=/path/to/your/android/sdk
./gradlew assembleDebug
adb install -r app/build/outputs/apk/debug/app-debug.apk
```

For the last line the phone needs USB debugging turned on. You can also copy the
APK to the phone and open it there.

Then:

1. Open **Tether Utility** and choose how the computer should reach the phone.
   - **Create a hotspot**: the app starts its own Wi-Fi network. Try this first.
     Many phones cannot be on Wi-Fi at the same time, so turn Wi-Fi off if it
     fails.
   - **Use my phone's hotspot or current Wi-Fi**: turn on the hotspot in Android's
     settings first, or have both on the same Wi-Fi.
2. Tap **Start sharing**. Android asks for permission the first time. "Nearby
   devices" (or location, before Android 13) is what it requires for a hotspot. The
   app does not read your location.
3. Leave the app or turn off the screen if you like. A notification stays, with a
   button to stop.

The screen shows the Wi-Fi name and password, then the address, port, username and
password for the computer. The QR code and **Copy pairing text** hold all of it.
**The username and password are new every time you start sharing.**

## 2. The computer

Install [Go](https://go.dev/dl/) 1.24 or newer, and get this repository. **Build
the command while you still have internet**, by running `help` once as shown below.

The first `connect` downloads sing-box (about 26 MB). If the computer has no other
connection, that goes through the phone.

### macOS and Linux

```sh
cd desktop
./tether.sh help
```

Join the phone's Wi-Fi. Then connect the whole computer:

```sh
sudo ./tether.sh connect
```

or only some apps:

```sh
./tether.sh connect --mode local
```

It asks for the address, port, username and password from the app. Press **Ctrl-C**
to disconnect.

### Windows

In PowerShell, in the `desktop` folder. For the whole computer, open PowerShell with
"Run as administrator".

```powershell
powershell -ExecutionPolicy Bypass -File .\tether.ps1 help
powershell -ExecutionPolicy Bypass -File .\tether.ps1 connect
powershell -ExecutionPolicy Bypass -File .\tether.ps1 connect --mode local
```

### Using `--mode local`

Set `127.0.0.1`, port `2080`, as the HTTP or SOCKS5 proxy in the app. For example:

```sh
curl -x socks5h://127.0.0.1:2080 https://example.com/
```

In Firefox: Settings → Network Settings → Manual proxy configuration → SOCKS Host
`127.0.0.1`, port `2080`, SOCKS v5, and "Proxy DNS when using SOCKS v5".

### Giving the details another way

```sh
./tether.sh connect --mode local --host 192.168.43.1 --port 1080 --user tu-abcde  # asks for the password only
./tether.sh connect --mode local --qr            # paste the app's pairing text
./tether.sh connect --mode local --qr < file     # read it from a file or a pipe
```

Scripts can set `TETHER_PASSWORD` or `TETHER_QR`. A password on the command line is
not accepted, because other users of the computer can see it there. For the same
reason do not write `sudo TETHER_PASSWORD=...`; use
`sudo --preserve-env=TETHER_PASSWORD ./tether.sh connect ...`.

### All commands

| | |
|---|---|
| `connect` | Connect until Ctrl-C. |
| `restore` | Put the network settings back after a crash, a kill or a restart. |
| `status` | Show whether you are connected and whether anything needs restoring. |
| `help` | Show all options. |
| `scan`, `probe`, `config`, `qr` | For troubleshooting. `help` explains them. |

`connect` and `restore` end with 0 when all is well, 1 when something failed, 2 for
wrong usage and 3 when network settings are still waiting to be restored.

## Troubleshooting

**The app cannot start a hotspot.** Turn off Wi-Fi and Android's own hotspot. Before
Android 13, Location must be on. If the phone does not let apps do it, use its own
hotspot with the second option.

**"The phone does not answer."** Is sharing still on? Is the computer on the phone's
Wi-Fi? Do address and port match the screen? `./tether.sh probe --host ADDRESS` checks
only this and sends no password.

**"The phone refused the username or password."** They change every time you start
sharing. Take them from the app again.

**"The last session did not end cleanly."** Run `sudo ./tether.sh restore`, on Windows
`tether.ps1 restore` as administrator. This is needed after the command was killed or
the computer lost power while connected. After `--mode local` no admin rights are
needed: `./tether.sh restore`.

**`restore` fails because a network adapter is gone for good.** Leave it out with
`--forget`, for example `sudo ./tether.sh restore --forget en7`. `status` shows the
names.

**Connected, but nothing loads.** Check that the phone itself is online. With
`--verbose` you see what the engine does. That output names the sites you visit, so
look through it before you share it.

**A company VPN or another tunnel is running.** Turn it off, or use `--mode local`.

### Restoring the network by hand

You need this only if `restore` itself fails. The original settings are in
`network-restore.json` in `/var/lib/tether-utility` (Linux),
`/Library/Application Support/tether-utility` (macOS) or
`C:\Program Files\tether-utility` (Windows). First restart the computer: that removes
the tunnel and its routes. Then:

macOS, for a Wi-Fi connection with automatic settings:

```sh
sudo networksetup -setdnsservers Wi-Fi Empty
sudo networksetup -setv6automatic Wi-Fi
```

Linux. IPv6 comes back by itself with the restart. If `/etc/resolv.conf` still says
"Written by Tether Utility", restart your network manager, or write your router's
address into it:

```sh
echo "nameserver 192.168.1.1" | sudo tee /etc/resolv.conf
```

Windows, in PowerShell as administrator, with your adapter's name:

```powershell
netsh interface ipv4 set dnsservers name="Wi-Fi" source=dhcp
Enable-NetAdapterBinding -Name "Wi-Fi" -ComponentID ms_tcpip6
```

Then delete `network-restore.json`.

## Security

- The proxy always asks for the username and password. They are random, made on the
  phone, new for each session and not stored there. Anyone who sees the screen or the
  QR code can use your connection until you stop sharing.
- **The Wi-Fi password is what protects the link.** SOCKS5 itself is not encrypted, so
  on a shared or open Wi-Fi others may be able to read the proxy password and any
  traffic that is not encrypted by itself, as HTTPS is. Prefer the app's own hotspot.
- The proxy listens only on the network you share over, never on mobile data. It
  reaches the public internet only. The phone itself, your home network, a company VPN
  and other private addresses are refused.
- The app does not log or store which sites are used. The computer keeps sing-box's
  warnings in memory only.
- The command does not write the password to disk or put it in process arguments.
- sing-box comes from its official GitHub releases. The version is pinned, and both
  the archive and the program must match SHA-256 hashes in this repository, at the
  download and at every start.
- In whole-computer mode sing-box and this command run with admin rights. `sudo` runs
  whatever is in your copy of this repository, so keep that folder yours.

**Your carrier.** Your contract still applies, including any rule about tethering or
sharing data. This project makes no promise that a carrier cannot notice sharing.

## Building and testing

```sh
scripts/test.sh                # all checks that change no network settings, side by side
scripts/test.sh go shell       # only some: go, vet, e2e, shell, android
scripts/test-tunnel-linux.sh   # whole-computer mode, in disposable Linux containers
```

The first needs Go; ShellCheck and the Android SDK are used if they are there. The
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
| `schemas/`, `testdata/qr/` | the pairing format, and samples that both sides test against |

The product name is in one place per platform: `android/app/src/main/res/values/strings.xml`
and `desktop/internal/brand/brand.go`.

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
- these commands on this page: everything under "Windows"; `sudo ./tether.sh connect`
  and `restore` on macOS; `restore --forget`; and "Restoring the
  network by hand"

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

- Signed releases and app stores: you get a debug build, made by yourself.
- `desktop/cmd/tether-utility-gui/`: the start of a desktop window. It cannot connect.
  `desktop/internal/helper`, `wrapper` and `settings` belong to it, and so do most files
  in `schemas/`.
- `android/unfinished/phone-to-phone/`: using a sharing phone from another phone. Not
  part of the app.
- `ios/`: a sketch for using a sharing phone from an iPhone. Never built.
- IPv6 through the tunnel, a limit on data or devices, and choosing the hotspot's name.

## Licences

sing-box is a separate program under the GNU GPL, version 3 or later, with an extra
condition about its name. It is not part of this repository. The command downloads it
from the project's own releases and keeps its licence file next to it.

This repository has no licence file yet.
