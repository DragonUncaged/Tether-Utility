# Troubleshooting

**Android does not install the app.** An older copy may be in the way: builds from
different computers usually have different keys. Uninstall the old one first. If Android asks whether your
browser may install apps, allow it.

**The download of the command fails or stops halfway.** Then the lines after it run all the same, with
whatever is in the folder: nothing, half of the program, or an older version. Delete the folder
`tether-utility-…` and run the whole block again. On the phone's hotspot your carrier may block the
download, so use other internet for it. If Linux has no `curl`, install it first. On Ubuntu and Debian
that is `sudo apt install curl`.

**macOS says that it cannot check `tether-utility`, or Windows says that it protected your PC.** You
downloaded the file with a browser, which marks it, and the program is not signed by Apple or
Microsoft. Delete it and download it with the command in the [README](../README.md#5-run-this-on-the-computer).

**"The program tether-utility is missing next to this script."** The script needs the program that
comes with it. Keep both in the folder that you unpacked, or download it again. If the program
disappears again on Windows, your virus scanner may have removed it.

**Which version of the app is this?** The start screen shows it at the bottom, for
example "Version 0.1.2 (11)". The number in brackets is higher in every newer build.

**The app says "Turn on your phone's hotspot", but the phone is on Wi-Fi.** It shares over its
own hotspot only. Turn the hotspot on, and the screen changes by itself.

**"No sharing phone found."** or **"The phone does not answer."** Is sharing still on?
Is the computer on the phone's hotspot? If a cable or another network is connected too, give the
address that the app shows under **Connection details** with `--host`, and `--port` if
it is not 1080. `./tether.sh probe --host ADDRESS` checks only this and sends no
password.

**"The other phone wants a username and password"** or **"does not ask for" them "any
more"** (in the app). Somebody changed **Require a password** on the sharing phone. Type
what it shows, or scan its code.

**"The phone refused the username or password"**, or `status` says that the login is new,
wanted or no longer taken. Somebody changed **Require a password** in the app. Connect
again, with what the app shows while it is sharing.

**"Your phone's hotspot went off"** (in the app). Some phones turn it off when nobody has used
it for a while, or when they join a Wi-Fi. Turn it on and start sharing again.

**`status` says "Not sure: this command cannot reach the phone".** It asks the phone itself, and
the system may not let it. macOS keeps some programs from the local network. If pages load,
you are connected. If they do not, the phone does not answer.

**"No sharing phone found"** (in the app). Is sharing on? Is this phone on the other
phone's hotspot? If Android says that this Wi-Fi has no internet, stay connected. If
that does not help, open **Connection details** and scan the code on the sharing phone.

**"Android did not allow the VPN."** Tap **Connect** again and choose OK. If Android does
not ask, another VPN app is set to "Always-on" in Android's VPN settings. Turn that off.

**A connected phone says "No internet from the other phone".** The sharing phone is out of reach or has
stopped sharing. It continues by itself when this phone is on the hotspot again and the
other one shares. The app looks once a minute, and at once when you open it.

**"The other phone already serves as many devices as its owner allows."** There is a limit under
**Advanced** on the sharing phone. Disconnect another device, wait a minute and a half, and connect
again. If this comes up while you are connected, another device has taken this computer's place. Just
wait: it goes on when there is room.

**No internet after "Disconnect".** "Block connections without VPN" is on in Android's
VPN settings. Turn it off there, or connect again.

**The connection ends by itself after a while.** Some phone makers stop apps in
the background. On the sharing phone, open **Advanced** in the app, tap **Battery saving** and choose
**Unrestricted**. On Android 15 that is behind **Allow background usage**. On Android 8 to 11 a list
opens instead. Tap **Not optimized** there and choose **All apps**. Then tap **Tether Utility** and choose
**Don't optimize**.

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

**"No sharing phone found."** Is the iPhone on that phone's hotspot, and does the phone
still say "Sharing is on"? If that does not help, open **Connection details** on both phones
and scan the code.

**"This iPhone could not join the sharing phone's Wi-Fi."** Join it in the Settings app and
tap **Connect**.

**"The other phone wants a username and password"**, or it **refused** the ones you typed, or it
**does not ask for** them **any more**. Somebody changed **Require a password** on that phone.
Connect again, with what it shows while it is sharing.

**"The other phone already serves as many devices as its owner allows."** There is a limit under
**Advanced** on that phone. A device that has left still counts for 90 seconds.

**The iPhone is offline while connected.** That is on purpose when the sharing phone does
not answer. Bring it back, or tap **Disconnect**. If the app is gone, turn the VPN off in
iOS's settings.

**The iPhone stays offline after an update of the app.** iOS has a fault with VPNs that are
on during an update. Restart the iPhone, and disconnect before the next update.

**Xcode cannot sign the app.** "Personal team" in the message means a free account, which
Apple does not let use VPN and hotspot features. If the name is taken, choose another
`APP_BUNDLE_ID` in `ios/Config/Signing.local.xcconfig`.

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
