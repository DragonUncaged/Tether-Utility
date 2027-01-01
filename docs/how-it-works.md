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

## The tunnel

Most apps know nothing about proxies. So sing-box adds a network adapter that exists only in
software, and the computer sends everything there: that is the tunnel. sing-box takes what
arrives and hands it to the app on the phone.

- **Why it needs the admin password:** only an admin may add an adapter, and change where the
  computer sends its traffic and looks up names. The command also switches IPv6 off, because
  it would go around the phone.
- **Afterwards:** Ctrl-C puts all of it back. After a crash or a restart, `restore` does.
- **When the phone disappears,** nothing loads. The computer does not go back to another
  connection until you press Ctrl-C.

On a computer where you have no admin password there is
[another way](commands.md#without-an-admin-password), for single apps.

## Phone to phone

Another Android phone can take the computer's place. There the app sets up a VPN that
only exists inside that phone. An engine in the app,
[hev-socks5-tunnel](https://github.com/heiher/hev-socks5-tunnel), turns what the other
apps send into connections to the sharing phone's proxy.

- The app looks for the sharing phone at the gateway of the Wi-Fi, which is where it is on
  its own hotspot. If it is not found there, open **Connection details** and scan the code on
  the sharing phone, or type its address.
- All apps go through it: TCP, UDP and name lookups, which ask 8.8.8.8 and 1.1.1.1
  through the sharing phone. Only the app itself is left out, because its connection to
  the sharing phone cannot go through itself.
- Android cuts the connections that apps had open before. They open them again, then
  through the sharing phone.
- IPv6 is refused while connected, so that nothing gets out that way.
- The app keeps at most 256 connections open. One more ends the one that has been quiet
  the longest.
- When the sharing phone disappears, the VPN stays and nothing gets through. The app
  says so, and continues by itself when the phone is back. Only **Disconnect** returns
  to the phone's own internet.
- Android leaves two gaps in every VPN: an app can tie a connection to a network card on
  purpose, and if the VPN's app is forced to stop, the phone uses its own internet
  again. To close both, open Android's VPN settings, tap the gear next to this app and
  turn on **Always-on VPN** and **Block connections without VPN**. The phone is then
  offline whenever it is not connected. It does not connect by itself, because the
  app does not keep the other phone's details.
- Android itself checks from time to time whether a network is online, and whether a DNS
  server supports encryption. It sends those checks outside every VPN. Some of Google's
  and the phone maker's own system apps are allowed to do the same.
- A phone cannot share and be connected at the same time. While it does one, the app does
  not offer the other.

## Limits

Under **Advanced** on the start screen, of the Android app and of the iPhone app, you can set how
many devices may use the phone at the same time, from 1 to 64. There is no limit unless you fill it
in, and the app remembers it.

A device counts until 90 seconds after its last connection. One device too many can reach
the app, but none of its connections work.

The app does not count data. Android itself does: in its data usage settings, what other devices
use is listed under this app.

## What is supported

| | |
|---|---|
| Sharing phone | Android 8.0 or newer. Sharing from an iPhone is [an experiment](#sharing-from-an-iphone). |
| Connecting phone | Android 8.0 or newer. An iPhone with iOS 17 or newer, not tried on an iPhone yet. |
| macOS | 13 or newer, Apple silicon and Intel |
| Linux | x86-64 and ARM64, with or without systemd-resolved |
| Windows | 10 and 11, x64 and ARM64 |
| Traffic | TCP and UDP over IPv4, and names resolved through the phone. While connected, IPv6 is switched off and `ping` does not work. |

The app to download is a small release build. The command is a ready-made
download for each system: `tether.sh` or `tether.ps1`, and next to it the program that it
starts. Neither is signed by Apple or Microsoft. In a copy of the code there is no program,
so there the scripts [build it with Go](build.md#mac-and-linux-command).

## On an iPhone

The iPhone app is written and its parts are tested on a Mac, but nobody has run it on an
iPhone yet. This is what it is made to do.

### Connecting to a sharing phone

You join the phone's hotspot in the Settings app, because no app can read its name and
password. On a hotspot the phone is the router of the Wi-Fi, and iOS tells the app the
router's address. So **Connect** finds the phone with nothing to scan or type, on the ports
1080 to 1089 like the desktop command. If that does not work, scan the QR code, which is under
**Connection details** on both phones.
A code that has a Wi-Fi name and password, as another program may write it, makes the
iPhone join by itself. So does the code in Android's own hotspot settings. The iPhone
leaves a Wi-Fi that it joined this way when you disconnect.

The app then starts a VPN. That is only what iOS calls it: there is no VPN server, and the
traffic goes to the sharing phone. An app extension takes every packet and gives it to
[hev-socks5-tunnel](https://github.com/heiher/hev-socks5-tunnel), which carries it through
the proxy, with a login if the phone wants one.

- **Nothing goes around it.** IPv4, IPv6 and names all go into the tunnel, and iOS is told
  to block what does not (`includeAllNetworks`). The extension reaches the phone over
  Wi-Fi only, never over mobile data. When the phone disappears the tunnel stays up, so
  the iPhone is offline until the phone is back or you disconnect.
- **What iOS keeps out all the same:** getting an address from the Wi-Fi, sign-in pages of
  networks, calls and similar services of your carrier over mobile data, and the
  connection to a watch and other accessories.
- **If iOS ends the extension**, for example for using too much memory, the VPN is off and
  the iPhone may use its own connection again. The app does not ask iOS to start it again,
  because it does not save the port and the login.
- **Names** are looked up on the sharing phone. The iPhone gets a placeholder address from
  198.19.0.0/16 for each. Only address lookups are answered, so an app that asks DNS for
  other things, such as mail servers, finds nothing. `ping` does not work.
- Carrier services such as MMS and calls over Wi-Fi go into the tunnel too and may not work
  while connected.
- The app passes the port and the login to the extension and never saves them. iOS keeps
  the phone's address with the VPN's settings. That is not enough to connect, so you
  cannot start the VPN from iOS's settings, only from the app.

### Sharing from an iPhone

This is an experiment. Two things stand in the way, and both are Apple's:

- **The hotspot.** Apps can neither turn on Personal Hotspot, nor tell whether it is on, nor
  read its name and password. You turn it on in the Settings app.
- **The proxy.** Only a VPN extension may run in the background for long, and Apple says
  not to put a proxy server into one
  ([TN3120](https://developer.apple.com/documentation/technotes/tn3120-expected-use-cases-for-network-extension-packet-tunnel-providers)).
  It is not forbidden by the system, and at least one app in the App Store offers something like it.
  But Apple gives no help with it, can refuse such an app, and can break it with any
  update. Reports differ on whether devices on the hotspot can reach such a proxy at all.

The app has it so that it can be tried, and says on the screen that it is an experiment. The proxy
has the same rules as the Android app: no login unless you turn on **Require a password**
under **Advanced**, the same [limit](#limits) on devices if you set one, only the public
internet, no record of what is visited.
The password setting and its login are kept in the iPhone's keychain. The proxy listens only on
the hotspot's own network, never on mobile data or Wi-Fi. iOS starts the hotspot's network
when the first device joins, so until then the app shows the address iPhones have always
used, 172.20.10.1.

## Good to know

- The app shares over the phone's own hotspot only, never over a Wi-Fi the phone has joined.
  It does not turn the hotspot on or off itself.
- Many phones cannot be on Wi-Fi and run a hotspot at the same time. Others can: they share
  the internet of that Wi-Fi, if they are online through it. Devices on that Wi-Fi cannot
  use the app.
- Android does not tell an app who has joined the hotspot, nor its name and password. The
  app says **Connected** once a computer or another phone uses it, and goes back to the
  instructions about 90 seconds after the last one disconnects, or after several
  minutes if it just goes out of range or to sleep.
- While nothing happens the app does nothing, to save the battery. It wakes up for the
  devices that use it, and when Android reports a change of its networks. A
  computer or phone that is connected looks once a minute whether the sharing phone is
  still there, and every 5 seconds while it is not.
- The app never shares over a USB cable or Bluetooth.
- You can leave the app or turn off the screen while sharing. A notification stays,
  with a button to stop.
- **Share internet**, a button for Android's quick settings, starts and stops sharing without the app
  on the screen. Add it there with the pencil. Share once in the app first. When sharing cannot
  start, because the hotspot is off for example, the button opens the app, which says what to do. A locked
  phone has to be unlocked to start, but not to stop.
- If Android ends the app while it shares, for example for lack of memory, Android starts it again
  after a second, or later if that happens often. It then shares at the same address and port, with the same
  settings. The devices lose the connections they had open. It does not come back after you have
  stopped it, when the hotspot has gone off or has another address, or more than 3 times in an hour.
- From Android 12 on, Android may refuse to let it come back. On an emulator with Android 15 it came back in 16 of 16
  trials, but not in two runs of the whole test. Once Android had refused it; the other time the reason is not known.
  It does not refuse an app that is left out of battery saving. The app
  asks about that once, and the setting is under **Advanced**.
- A phone that uses another phone's internet does not connect again by itself if Android ends the app. It
  then uses its own internet, unless you have turned on the two settings
  [above](#phone-to-phone).
- **Connection details** has the address, the port, a QR code and **Copy pairing text**.
  Both of those hold the username and password too, if the app asks for them.
- `connect` first looks for the phone at this computer's gateway, which is where it is on
  a hotspot. If it is not there, `connect` looks through the network and asks you before
  it uses what it finds.
- Sharing stops when the hotspot goes off. Start it again when the hotspot is back on.
- The first `connect` downloads sing-box, about 26 MB. If the computer has no other
  connection, that goes through the phone.

## Security

- **By default the app asks for no login.** Everybody who has the hotspot's password can use
  the phone's internet through it, as with any hotspot. Give it a password: the app cannot
  see whether Android's own hotspot has one.
- **Require a password**, under **Advanced** on the start screen, makes the app ask for a
  username and password. It fills in random ones, and you can type your own. They stay in
  the app's private storage, not encrypted and not in backups, until you change them.
- SOCKS5 itself is not encrypted. On a hotspot without a password others may be able to read that
  password and any traffic that is not encrypted by itself, as HTTPS is.
- Any device can answer like the phone. `connect` trusts the gateway without asking,
  because your traffic goes through it anyway, and asks about every other device.
- The proxy listens only on the hotspot, never on mobile data or a Wi-Fi the phone has joined. It
  reaches the public internet only. The phone itself, your home network, a company VPN
  and other private addresses are refused.
- A connecting phone sends the password only over Wi-Fi, a cable or Bluetooth, never over
  mobile data, and keeps it in memory only. It cannot tell phones apart: on another Wi-Fi
  it would use a proxy that answers at the gateway or the same address. Tap **Disconnect**
  when you leave.
- The app does not log or store which sites are used. The computer keeps sing-box's
  warnings in memory only.
- The command does not write the password to disk or put it in process arguments.
- sing-box comes from its official GitHub releases. The version is pinned, and both
  the archive and the program must match SHA-256 hashes in this repository, at the
  download and at every start.
- The iPhone app's tunnel engine is built from its source code. The version is pinned and
  the archive must match a SHA-256 hash in `ios/engine/build.sh`.
- sing-box and this command run with admin rights while connected. `sudo` runs
  whatever is in the folder with `tether.sh`, so keep that folder yours. The command
  keeps its own files in a folder that only an admin can change, and refuses any other.

**Your carrier.** Your contract still applies, including any rule about tethering or
sharing data. This project makes no promise that a carrier cannot notice sharing.

## Licences

sing-box is a separate program under the GNU GPL, version 3 or later, with an extra
condition about its name. It is not part of this repository. The command downloads it
from the project's own releases and keeps its licence file next to it.

The download of the command contains Go's standard library and the packages `golang.org/x/sys`
and `golang.org/x/term`, all under a BSD licence. The texts are in `LICENCES.txt` next to it.

hev-socks5-tunnel and the libraries in it (hev-socks5-core, hev-task-system, lwIP and
LibYAML) are under the MIT and BSD licences. Their source is not in this repository
either: the build downloads one pinned version, checks its SHA-256 hash and compiles it
into the Android app. AndroidX, Jetpack Compose, CameraX, Kotlin and ZXing are under the Apache
License 2.0. The app shows all these licences under **Licences**, on the
screen for connecting to another phone.

The iPhone app contains hev-socks5-tunnel and its libraries too, and shows their licences under
**Licences** on the **Connect** tab. The texts are in `ios/App/licences.txt`. `ios/engine/build.sh`
stops if one of them is not the same as in the source it builds.

This repository has no licence file yet.
