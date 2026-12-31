# Troubleshooting

**Android does not install the app.** An older copy may be in the way: debug builds from
different computers have different keys. Uninstall the old one first.

**The app cannot start a hotspot.** Turn off Wi-Fi and Android's own hotspot. Before
Android 13, Location must be on. If the phone does not let apps do it, use its own
hotspot with the second option.

**"No sharing phone found."** or **"The phone does not answer."** Is sharing still on? Is
the computer on the phone's Wi-Fi? Some shared Wi-Fi networks keep devices apart; use the
phone's hotspot there. If a cable or another network is connected too, give the address
that the app shows with `--host`, and `--port` if it is not 1080. `./tether.sh probe --host ADDRESS` checks only this and sends no password.

**"The other phone wants a username and password"** or **"does not ask for" them "any
more"** (in the app). Somebody changed **Require a password** on the sharing phone. Scan
its code again, or type what it shows.

**"The phone refused the username or password"**, or `status` says that the login is new,
wanted or no longer taken. Somebody changed **Require a password** in the app. Connect
again, with what the app shows while it is sharing.

**"The phone is now on another network"** (in the app). Sharing without a password does not
move to another network by itself. Look which one the phone is on and start again.

**The connecting phone does not join the Wi-Fi.** Android shows a window with the name
of the Wi-Fi; choose it there. Before Android 10, or if that fails, join it in Android's
Wi-Fi settings and tap **Connect** again. If Android says that the Wi-Fi has no
internet, stay connected. That is normal here.

**"Android did not allow the VPN."** Tap **Connect** again and choose OK. If Android does
not ask, another VPN app is set to "Always-on" in Android's VPN settings. Turn that off.

**A connected phone says "No internet".** The sharing phone is out of reach or has
stopped sharing. It continues by itself when the phone is back. If the app's own hotspot
was started again, it has a new name and password: tap **Disconnect** and scan the new code.

**Connected, but every site is refused.** The sharing phone may have a limit on devices.
Disconnect another one and wait 30 seconds.

**No internet after "Disconnect".** "Block connections without VPN" is on in Android's
VPN settings. Turn it off there, or connect again.

**The connection ends by itself after a while.** Some phone makers stop apps in
the background. Allow this one to run there, in Android's battery settings.

**"The last session did not end cleanly."** The command was killed, or the computer lost
power, while connected. Run `restore`. After `--mode local` it needs no admin rights.

**`restore` fails because a network adapter is gone for good.** Leave it out with
`--forget`, for example `sudo ./tether.sh restore --forget en7`. `status` shows the
names.

**`restore` says it cannot tell** which network service, adapter or start of the computer
the saved settings belong to. Then it changes nothing and keeps them. Do what the message
says, or restore the network by hand as described below.

**"Another program uses the routing rule numbers"** or **"the IPv6 route … could not be
restored afterwards"** (Linux). `connect` stops before it changes anything, because it
could not undo it cleanly. Use `--mode local`, or remove what the message names.

**"… is not safe to use with admin rights."** Other programs can change the folder that
the message names, so its contents cannot be trusted. Make it, and every folder above it,
writable by the admin only.

**Connected, but nothing loads.** Check that the phone itself is online. With
`--verbose` you see what the engine does. That output names the sites you visit, so
look through it before you share it.

**A company VPN or another tunnel is running.** Turn it off, or use `--mode local`.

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
