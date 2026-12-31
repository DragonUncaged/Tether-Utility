# Tether Utility

Use your Android phone's internet on your computer, or on another Android phone.

**You need** an Android phone (Android 8 or newer) and a computer with macOS, Windows 10 or 11, or Linux. For a second
Android phone instead of a computer, see [Connect another Android phone](#connect-another-android-phone).

## Set up once

**On the phone.** Open the [download page](https://github.com/DragonUncaged/Tether-Utility/releases), download the
newest `.apk` file and open it. If Android asks, allow your browser to install apps.

**On the computer.** Do this while it still has its normal internet.

1. Install [Go](https://go.dev/dl/) and [Git](https://git-scm.com/downloads).
2. Open a terminal and run this:

<details open>
<summary><b>Mac or Linux</b></summary>

```sh
git clone https://github.com/DragonUncaged/Tether-Utility.git
cd Tether-Utility/desktop
./tether.sh help
```

</details>

<details>
<summary><b>Windows (PowerShell)</b></summary>

```powershell
git clone https://github.com/DragonUncaged/Tether-Utility.git
cd Tether-Utility\desktop
powershell -ExecutionPolicy Bypass -File .\tether.ps1 help
```

</details>

## Step 1: on your phone

<table>
<tr>
<td width="33%" align="center" valign="top">
<b>1. Turn on the hotspot</b><br><br>
<img src="docs/images/hotspot.jpg" width="220" alt="The app says: Turn on your phone's hotspot. The button opens the hotspot settings."><br><br>
Open the app and tap <b>Open hotspot settings</b>. Turn Wi-Fi off, so the phone uses mobile data.
</td>
<td width="33%" align="center" valign="top">
<b>2. Tap Start sharing</b><br><br>
<img src="docs/images/start.jpg" width="220" alt="The app says: Your phone's hotspot is on. The button says Start sharing."><br><br>
Come back to the app. It sees that the hotspot is on.
</td>
<td width="33%" align="center" valign="top">
<b>3. Leave it on</b><br><br>
<img src="docs/images/sharing.jpg" width="220" alt="The app says: Sharing is on. It asks what the other device is, and shows the command to run on a Mac."><br><br>
Keep the hotspot on, and go to your computer.
</td>
</tr>
</table>

## Step 2: on your computer

1. In the Wi-Fi menu, join your phone's hotspot.
2. In the terminal, still in the `desktop` folder, run this:

<details open>
<summary><b>Mac or Linux</b></summary>

```sh
./tether.sh connect
```

</details>

<details>
<summary><b>Windows (PowerShell)</b></summary>

```powershell
powershell -ExecutionPolicy Bypass -File .\tether.ps1 connect
```

</details>

It asks for the password you use to log in to the computer, because it changes the computer's network settings. The
password does not show while you type. Windows asks **Yes** or **No** instead and goes on in a new window.

It finds the phone by itself. Wait for **Connected**, and leave this window open:

<img src="docs/images/terminal.png" width="640" alt="The terminal after the command: it asks for the admin password, finds the phone and says: Connected. Everything on this computer now uses the phone.">

That is all. Every app on the computer now uses your phone's internet. The phone says **Connected** too:

<img src="docs/images/connected.jpg" width="220" alt="The app says: Connected. One device.">

## Connect another Android phone

Put the app on that phone too, and do [Step 1](#step-1-on-your-phone) on the phone that shares. Then, on the other phone:

<table>
<tr>
<td width="25%" align="center" valign="top">
<b>1. Open the app</b><br><br>
<img src="docs/images/hotspot.jpg" width="180" alt="The start screen, with the entry Use another phone's internet."><br><br>
Tap <b>Use another phone's internet</b>.
</td>
<td width="25%" align="center" valign="top">
<b>2. Join the hotspot</b><br><br>
<img src="docs/images/phone-join.jpg" width="180" alt="The app says: Join the other phone's hotspot. The button opens the Wi-Fi settings."><br><br>
Tap <b>Wi-Fi settings</b> and join the first phone's hotspot.
</td>
<td width="25%" align="center" valign="top">
<b>3. Tap Connect</b><br><br>
<img src="docs/images/phone-connect.jpg" width="180" alt="The app says: Use the other phone's internet. The button says Connect."><br><br>
Come back to the app. If Android asks to allow a VPN, tap <b>OK</b>.
</td>
<td width="25%" align="center" valign="top">
<b>4. Use any app</b><br><br>
<img src="docs/images/phone-connected.jpg" width="180" alt="The app says: Connected. All apps on this phone use the other phone."><br><br>
Tap <b>Disconnect</b> when you are done.
</td>
</tr>
</table>

## When you are done

1. On the computer, press **Ctrl-C** in that window. This puts the network settings back.
2. On the phone, tap **Stop sharing** and turn the hotspot off.

## Questions

**Can I add a password?** Yes. Before you start sharing, open **Advanced** in the app and turn on **Require a password**.
The other device then asks for it. Without it, everyone who has your hotspot's password can use the app.

**Is there an iPhone app?** Yes, for using a sharing phone from an iPhone. You have to
[build it yourself](docs/build.md#iphone-app), and nobody has tried it on an iPhone yet.

**Something does not work?** See [Troubleshooting](docs/troubleshooting.md).

**Has it been tested?** Partly. On 31 December 2026 a whole Mac used the internet of one real Android phone for almost
an hour, with an earlier version of the app. Sites loaded, sometimes slowly, and we do not know why. Ctrl-C put the
Mac's network settings back. This version of the app has not been on a real phone yet. Nobody has used it on a real
Windows computer or between two real phones.
[Everything that was tested](docs/development.md#what-was-tested)

## More

[All commands](docs/commands.md) · [Build it yourself](docs/build.md) · [How it works](docs/how-it-works.md) ·
[Testing and open work](docs/development.md)
