# Troubleshooting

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

## On an iPhone

**"This iPhone could not join the sharing phone's Wi-Fi."** Join it in the Settings app,
leave the two Wi-Fi fields in the app empty, and connect.

**"The sharing phone refused the username or password."** Scan the code again. It is a new
one every time the phone starts sharing.

**The iPhone is offline while connected.** That is on purpose when the sharing phone does
not answer. Bring it back, or tap **Disconnect**. If the app is gone, turn the VPN off in
iOS's settings.

**The iPhone stays offline after an update of the app.** iOS has a fault with VPNs that are
on during an update. Restart the iPhone, and disconnect before the next update.

**Xcode cannot sign the app.** "Personal team" in the message means a free account, which
Apple does not let use VPN and hotspot features. If the name is taken, choose another
`APP_BUNDLE_ID` in `ios/Config/Signing.xcconfig`.

**Sharing from the iPhone stays at "Waiting for the first device".** Open Personal Hotspot
in the Settings app, stay on that screen, and join from the other device. If it is joined
and nothing changes, your iOS version does not allow it. This part is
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

Then delete `network-restore.json`.
