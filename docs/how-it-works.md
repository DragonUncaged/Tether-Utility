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
| Phone | Android 8.0 or newer. Sharing from an iPhone is [an experiment](#sharing-from-an-iphone). |
| iPhone | iOS 17 or newer, to connect to a sharing phone. Not tried on an iPhone yet. |
| macOS | Apple silicon and Intel |
| Linux | x86-64 and ARM64, with or without systemd-resolved |
| Windows | 10 and 11, x64 and ARM64 |
| Traffic | TCP and UDP over IPv4, and names resolved through the phone. In whole-computer mode IPv6 is switched off, and `ping` does not work. |

There are no ready-made downloads yet, so you build both parts yourself. That
takes one command each.

## On an iPhone

The iPhone app is written and its parts are tested on a Mac, but nobody has run it on an
iPhone yet. This is what it is made to do.

### Connecting to a sharing phone

The app reads the QR code, joins the phone's Wi-Fi and starts a VPN. "VPN" is only what
iOS calls it: there is no VPN server, and the traffic goes to the sharing phone. An app
extension takes every packet and gives it to
[hev-socks5-tunnel](https://github.com/heiher/hev-socks5-tunnel), which carries it through
the proxy with its username and password.

- **Nothing goes around it.** IPv4, IPv6 and names all go into the tunnel, and iOS is told
  to block what does not (`includeAllNetworks`). The extension reaches the phone over
  Wi-Fi only, never over mobile data. When the phone disappears the tunnel stays up, so
  the iPhone is offline until the phone is back or you disconnect.
- **What iOS keeps out all the same:** getting an address from the Wi-Fi, sign-in pages of
  networks, calls and similar services of your carrier over mobile data, and the
  connection to a watch and other accessories.
- **If iOS ends the extension**, for example for using too much memory, the VPN is off and
  the iPhone may use its own connection again. The app does not ask iOS to start it again,
  because the login is not saved anywhere.
- **Names** are looked up on the sharing phone. The iPhone gets a placeholder address from
  198.19.0.0/16 for each. Only address lookups are answered, so an app that asks DNS for
  other things, such as mail servers, finds nothing. `ping` does not work.
- Carrier services such as MMS and calls over Wi-Fi go into the tunnel too and may not work
  while connected.
- The username and password are passed to the extension and never saved. So you cannot
  start the VPN from iOS's settings, only from the app.

### Sharing from an iPhone

This is an experiment. Two things stand in the way, and both are Apple's:

- **The hotspot.** Apps can neither turn on Personal Hotspot nor read its name and
  password. You turn it on in the Settings app, and type name and password into the app if
  you want them in the QR code.
- **The proxy.** Only a VPN extension may run in the background for long, and Apple says
  not to put a proxy server into one
  ([TN3120](https://developer.apple.com/documentation/technotes/tn3120-expected-use-cases-for-network-extension-packet-tunnel-providers)).
  It is not forbidden by the system, and at least one app in the App Store offers something like it.
  But Apple gives no help with it, can refuse such an app, and can break it with any
  update. Reports differ on whether devices on the hotspot can reach such a proxy at all.

The app has it so that it can be tried, and says "Experimental" on the screen. The proxy
has the same rules as the Android app: a new login for each session, the same limits,
only the public internet, no record of what is visited. It listens only on the hotspot's
own network, never on mobile data or Wi-Fi. iOS starts the hotspot's network when the first
device joins, so until then the app shows the address iPhones have always used,
172.20.10.1.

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

- The iPhone app's tunnel engine is built from its source code. The version is pinned and
  the archive must match a SHA-256 hash in `ios/engine/build.sh`.

## Licences

sing-box is a separate program under the GNU GPL, version 3 or later, with an extra
condition about its name. It is not part of this repository. The command downloads it
from the project's own releases and keeps its licence file next to it.

The iPhone app contains hev-socks5-tunnel, which is built from source into it. It is
under the MIT licence, and so are the parts it brings along: hev-task-system,
hev-socks5-core and yaml. Another, lwIP, is under the 3-clause BSD licence. Whoever passes
the built app on has to pass their licence texts on with it. They are in the source
archive that `ios/engine/build.sh` downloads.

This repository has no licence file yet.
