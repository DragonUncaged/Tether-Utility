# Troubleshooting

**The app cannot start a hotspot.** Turn off Wi-Fi and Android's own hotspot. Before
Android 13, Location must be on. If the phone does not let apps do it, use its own
hotspot with the second option.

**"The phone does not answer."** Is sharing still on? Is the computer on the phone's
Wi-Fi? Do address and port match the screen? `./tether.sh probe --host ADDRESS` checks
only this and sends no password.

**"The phone refused the username or password."** They change every time you start
sharing. Take them from the app again.

**The connecting phone does not join the Wi-Fi.** Android shows a window with the name
of the Wi-Fi; choose it there. Before Android 10, or if that fails, join it in Android's
Wi-Fi settings and tap **Connect** again. If Android says that the Wi-Fi has no
internet, stay connected. That is normal here.

**"Android did not allow the VPN."** Tap **Connect** again and choose OK. If Android does
not ask, another VPN app is set to "Always-on" in Android's VPN settings. Turn that off.

**A connected phone says "No internet".** The sharing phone is out of reach or has
stopped sharing. It continues by itself when the phone is back. If sharing was started
again, there is a new password: tap **Disconnect** and scan the new code.

**Connected, but every site is refused.** The sharing phone may have a limit on devices.
Disconnect another one and wait 30 seconds.

**No internet after "Disconnect".** "Block connections without VPN" is on in Android's
VPN settings. Turn it off there, or connect again.

**The connection ends by itself after a while.** Some phone makers stop apps in
the background. Allow this one to run there, in Android's battery settings.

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

Then delete `network-restore.json`.
