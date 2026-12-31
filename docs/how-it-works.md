# How it works

```
 computer                                     phone                     internet
┌──────────────────────────┐  Wi-Fi   ┌──────────────────────┐
│ your apps → sing-box ────┼─────────▶│ Tether Utility app   │──▶ mobile data
│ (started by tether.sh /  │  SOCKS5  │ (SOCKS5 proxy)       │    or whatever the
│  tether.ps1)             │          │                      │    phone is using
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

The app is a debug build: there is no signed release yet. The command has no download.
`tether.sh` and `tether.ps1` build it with Go when they first run. Go then downloads two
packages. On a hotspot that gives the computer no internet of its own this fails, because
the command that could use the phone does not exist yet. So run `help` once before you
join the hotspot.

## Good to know

- The app shares over the phone's own hotspot, or over the Wi-Fi the phone is on when the
  hotspot is off. It does not turn the hotspot on or off itself.
- Many phones cannot be on Wi-Fi and run a hotspot at the same time.
- Android does not tell an app who has joined the hotspot, nor its name and password. The
  app says **Connected** once a computer loads something through it, and goes back to the
  instructions about 30 seconds after the last computer disconnects, or after several
  minutes if it just goes out of range or to sleep.
- The app never shares over a USB cable or Bluetooth.
- You can leave the app or turn off the screen while sharing. A notification stays,
  with a button to stop.
- **Connection details** has the address, the port, a QR code and **Copy pairing text**.
  Both of those hold the username and password too, if the app asks for them.
- `connect` first looks for the phone at this computer's gateway, which is where it is on
  a hotspot. If it is not there, `connect` looks through the network and asks you before
  it uses what it finds.
- Without a password, sharing stops when the phone changes to another network. Start it
  again if you want to share there too.
- The first `connect` downloads sing-box, about 26 MB. If the computer has no other
  connection, that goes through the phone.

## Security

- **By default the app asks for no login.** Whoever is on the same network can use the
  phone's internet through it:
  - On a hotspot that is everybody who has the hotspot's password, as with any hotspot.
    Give it a password: the app cannot see whether Android's own hotspot has one.
  - On a Wi-Fi the phone has joined, it is everybody on that Wi-Fi, strangers in a café
    included. The app says so while it shares.
- **Require a password**, under **Advanced** on the start screen, makes the app ask for a
  username and password. It fills in random ones, and you can type your own. They stay in
  the app's private storage, not encrypted and not in backups, until you change them.
- SOCKS5 itself is not encrypted. On an open Wi-Fi others may be able to read that
  password and any traffic that is not encrypted by itself, as HTTPS is.
- Any device can answer like the phone. `connect` trusts the gateway without asking,
  because your traffic goes through it anyway, and asks about every other device.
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
  whatever is in your copy of this repository, so keep that folder yours. The command
  keeps its own files in a folder that only an admin can change, and refuses any other.

**Your carrier.** Your contract still applies, including any rule about tethering or
sharing data. This project makes no promise that a carrier cannot notice sharing.

## Licences

sing-box is a separate program under the GNU GPL, version 3 or later, with an extra
condition about its name. It is not part of this repository. The command downloads it
from the project's own releases and keeps its licence file next to it.

This repository has no licence file yet.
