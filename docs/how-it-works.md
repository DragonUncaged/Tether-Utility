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
  platform 36 and build tools 35.0.0 are enough. You can also copy the APK to the phone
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

This repository has no licence file yet.
