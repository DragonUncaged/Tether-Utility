# How it works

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

## Phone to phone

Another Android phone can take the computer's place. There the app sets up a VPN that
only exists inside that phone. An engine in the app,
[hev-socks5-tunnel](https://github.com/heiher/hev-socks5-tunnel), turns what the other
apps send into connections to the sharing phone's proxy.

- All apps go through it: TCP, UDP and name lookups, which ask 8.8.8.8 and 1.1.1.1
  through the sharing phone. Only the app itself is left out, because its connection to
  the sharing phone cannot go through itself.
- IPv6 is refused while connected, so that nothing gets out that way.
- When the sharing phone disappears, the VPN stays and nothing gets through. The app
  says so, and continues by itself when the phone is back. Only **Disconnect** returns
  to the phone's own internet.
- Android leaves two gaps in every VPN: an app can tie a connection to a network card on
  purpose, and if the VPN's app is forced to stop, the phone uses its own internet
  again. To close both, open Android's VPN settings, tap the gear next to this app and
  turn on **Always-on VPN** and **Block connections without VPN**. The phone is then
  offline whenever it is not connected. It cannot connect by itself, because every
  sharing session has a new password.
- Android itself checks from time to time whether a network is online, and whether a DNS
  server supports encryption. It sends those checks outside every VPN. Some of Google's
  and the phone maker's own system apps are allowed to do the same.
- A phone cannot share and be connected at the same time.

## Limits

Before you start sharing you can set how many devices may use the phone at the same
time, and after how much data sharing stops. Both are off unless you fill them in, and
the app remembers them.

- A device counts until 30 seconds after its last connection. One device too many can
  log in, but none of its connections work.
- Data counts in both directions, from the start of the session. Your carrier may count
  a little more, because the phone's own apps and the overhead come on top.

## What is supported

| | |
|---|---|
| Sharing phone | Android 8.0 or newer. An iPhone cannot share this way; `ios/` is an unfinished sketch of the receiving side. |
| Connecting phone | Android 8.0 or newer. Joining the Wi-Fi from the app needs Android 10; before that you join it in the settings. |
| macOS | Apple silicon and Intel |
| Linux | x86-64 and ARM64, with or without systemd-resolved |
| Windows | 10 and 11, x64 and ARM64 |
| Traffic | TCP and UDP over IPv4, and names resolved through the phone. In whole-computer mode and on a connected phone IPv6 is switched off, and `ping` does not work. |

There are no ready-made downloads yet, so you build both parts yourself. That
takes one command each.

## Good to know

- Android asks for "Nearby devices", or for location before Android 13, because it
  requires that of any app that starts a hotspot. The app does not read your location.
- Many phones cannot be on Wi-Fi and run a hotspot at the same time.
- With **Use my phone's hotspot or current Wi-Fi**, turn on the hotspot in Android's
  settings first, or have the phone and the computer on the same Wi-Fi.
- You can leave the app or turn off the screen while sharing. A notification stays,
  with a button to stop.
- The QR code and **Copy pairing text** hold everything the screen shows, passwords
  included.
- The first `connect` downloads sing-box, about 26 MB. If the computer has no other
  connection, that goes through the phone.
- Android Studio is not required to build the app. JDK 17 and the Android SDK with
  platform 36, build tools 35.0.0 and NDK 28.2.13676358 are enough. The build downloads
  what is missing if you have accepted the SDK licences; the NDK alone is about 1 GB.
  The folder must not have a space in its path. You can also copy the APK to the phone
  and open it there.
- To check `--mode local`, run
  `curl -x socks5h://127.0.0.1:2080 https://example.com/`. The port accepts both HTTP and
  SOCKS5.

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
- A connecting phone sends the password only over Wi-Fi, a cable or Bluetooth, never over
  mobile data, and keeps it in memory only.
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

## Licences

sing-box is a separate program under the GNU GPL, version 3 or later, with an extra
condition about its name. It is not part of this repository. The command downloads it
from the project's own releases and keeps its licence file next to it.

hev-socks5-tunnel and the libraries in it (hev-socks5-core, hev-task-system, lwIP and
LibYAML) are under the MIT and BSD licences. Their source is not in this repository
either: the build downloads one pinned version, checks its SHA-256 hash and compiles it
into the app. AndroidX, Jetpack Compose, CameraX, Kotlin and ZXing are under the Apache
License 2.0. The app shows all these licences under **Licences**.

This repository has no licence file yet.
