# Troubleshooting

**Android does not install the app.** An older copy may be in the way: debug builds from
different computers have different keys. Uninstall the old one first.

**Which version of the app is this?** The start screen shows it at the bottom, for
example "Version 0.1.0 (3)". The number in brackets is higher in every newer build.

**The app says "Your phone is on Wi-Fi", but you want to use the hotspot.** Turn the
hotspot on. The app always prefers it, and the screen changes by itself.

**"No sharing phone found."** or **"The phone does not answer."** Is sharing still on?
Is the computer on the phone's Wi-Fi? Some shared Wi-Fi networks keep devices apart; use
the phone's hotspot there. If a cable or another network is connected too, give the
address that the app shows under **Connection details** with `--host`, and `--port` if
it is not 1080. `./tether.sh probe --host ADDRESS` checks only this and sends no
password.

**"The other phone wants a username and password"** or **"does not ask for" them "any
more"** (in the app). Somebody changed **Require a password** on the sharing phone. Type
what it shows, or scan its code.

**"The phone refused the username or password"**, or `status` says that the login is new,
wanted or no longer taken. Somebody changed **Require a password** in the app. Connect
again, with what the app shows while it is sharing.

**"The phone is now on another network"** (in the app). Sharing without a password does not
move to another network by itself. Look which one the phone is on and start again.

**"No sharing phone found"** (in the app). Is sharing on? Is this phone on the other
phone's hotspot? If Android says that this Wi-Fi has no internet, stay connected. If both
phones are on somebody else's Wi-Fi, open **Connection details** and scan the code on the
sharing phone.

**"Android did not allow the VPN."** Tap **Connect** again and choose OK. If Android does
not ask, another VPN app is set to "Always-on" in Android's VPN settings. Turn that off.

**A connected phone says "No internet from the other phone".** The sharing phone is out of reach or has
stopped sharing. It continues by itself when this phone is on the hotspot again and the
other one shares. The app looks once a minute, and at once when you open it.

**Connected, but every site is refused.** The sharing phone may have a limit on devices.
Disconnect another one and wait a minute and a half.

**No internet after "Disconnect".** "Block connections without VPN" is on in Android's
VPN settings. Turn it off there, or connect again.

**The connection ends by itself after a while.** Some phone makers stop apps in
the background. Allow this one to run there, in Android's battery settings.

**"The last session did not end cleanly."** The command was killed, or the computer lost
power, while connected. Run `./tether.sh restore`.

**`restore` fails because a network adapter is gone for good.** Leave it out with
`--forget`, for example `./tether.sh restore --forget en7`. `status` shows the
names.

**`restore` says it cannot tell** which network service, adapter or start of the computer
the saved settings belong to. Then it changes nothing and keeps them. Do what the message
says, or restore the network by hand as described below.

**"Another program uses the routing rule numbers"** or **"the IPv6 route … could not be
restored afterwards"** (Linux). `connect` stops before it changes anything, because it
could not undo it cleanly. Remove what the message names, or connect
[without an admin password](commands.md#without-an-admin-password).

**"… is not safe to use with admin rights."** Other programs can change the folder that
the message names, so its contents cannot be trusted. Make it, and every folder above it,
writable by the admin only.

**Connected, but nothing loads.** Check that the phone itself is online. With
`--verbose` you see what the engine does. That output names the sites you visit, so
look through it before you share it.

**A company VPN or another tunnel is running.** Turn it off first.

## On an iPhone

**"No sharing phone answers."** Is the iPhone on that phone's hotspot, and does the phone
still say "Sharing is on"? If it shares over a Wi-Fi instead of its hotspot, open
**Connection details** on both phones and scan the code.

**"This iPhone could not join the sharing phone's Wi-Fi."** Join it in the Settings app and
tap **Connect**.

**"The other phone wants a password"**, or it refused the one you typed. Somebody turned on
**Require a password** on that phone. Type what it shows while it is sharing.

**The iPhone is offline while connected.** That is on purpose when the sharing phone does
not answer. Bring it back, or tap **Disconnect**. If the app is gone, turn the VPN off in
iOS's settings.

**The iPhone stays offline after an update of the app.** iOS has a fault with VPNs that are
on during an update. Restart the iPhone, and disconnect before the next update.

**Xcode cannot sign the app.** "Personal team" in the message means a free account, which
Apple does not let use VPN and hotspot features. If the name is taken, choose another
`APP_BUNDLE_ID` in `ios/Config/Signing.xcconfig`.

**The computer cannot find a sharing iPhone.** Open Personal Hotspot in the Settings app,
stay on that screen, and join from the computer. If it has joined and the command still
finds nothing, your iOS version may not allow it. This part is
[an experiment](how-it-works.md#sharing-from-an-iphone).

## Restoring the network by hand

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

Then delete `network-restore.json`, and `session.json` next to it if it is there.
