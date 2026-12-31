# Tether Utility

Use your Android phone's internet on your computer, or on another Android phone.

**You need** a phone with Android 8 or newer, and a computer with Windows 10 or 11, macOS 12 or newer, or Linux.

## 1. Put the app on your phone

On the phone, open this link and then the file it downloads:

**[Download the app](https://github.com/DragonUncaged/Tether-Utility/releases/download/v0.1.0/tether-utility-0.1.0.apk)**

If Android asks, allow your browser to install apps.

## 2. Start sharing

On the phone:

1. Turn Wi-Fi off, so that the phone uses mobile data.
2. Turn the hotspot on.
3. Open the app and tap **Start sharing**.

## 3. Connect your computer

Choose your system: [Windows](#windows) · [Mac](#mac) · [Linux](#linux)

### Windows

**Once:** stay on your normal internet. Open **PowerShell** from the Start menu and paste this:

```powershell
curl.exe -fLO https://github.com/DragonUncaged/Tether-Utility/releases/download/v0.1.0/tether-utility-windows.zip
tar.exe -xf tether-utility-windows.zip
cd tether-utility-windows
```

If your computer has an ARM processor, write `windows-arm64` instead of `windows` in all three lines.

**Then** join the phone's hotspot in the Wi-Fi menu, and run this in the same window:

```powershell
powershell -ExecutionPolicy Bypass -File .\tether.ps1 connect
```

Windows asks **Yes** or **No**, because this changes the computer's network settings. It calls the publisher unknown,
because the program is not signed. After **Yes** it goes on in a new window.

### Mac

**Once:** stay on your normal internet. Open the **Terminal** app and paste this:

```sh
curl -fLO https://github.com/DragonUncaged/Tether-Utility/releases/download/v0.1.0/tether-utility-mac.tar.gz
tar -xzf tether-utility-mac.tar.gz
cd tether-utility-mac
```

**Then** join the phone's hotspot in the Wi-Fi menu, and run this in the same window:

```sh
./tether.sh connect
```

It asks for the password you use to log in to the Mac, because it changes the Mac's network settings. The password does
not show while you type.

### Linux

**Once:** stay on your normal internet. Open a terminal and paste this:

```sh
curl -fLO https://github.com/DragonUncaged/Tether-Utility/releases/download/v0.1.0/tether-utility-linux-x64.tar.gz
tar -xzf tether-utility-linux-x64.tar.gz
cd tether-utility-linux-x64
```

If your computer has an ARM processor, such as a Raspberry Pi, write `arm64` instead of `x64` in all three lines. If
`curl` is missing, install it first. On Ubuntu and Debian that is `sudo apt install curl`.

**Then** join the phone's hotspot in the Wi-Fi menu, and run this in the same window:

```sh
./tether.sh connect
```

It asks for the password you use to log in to the computer, because it changes the computer's network settings. The
password does not show while you type.

### On every system

- Wait for **Connected**. Now every app on the computer uses the phone's internet. Leave the window open.
- The first time, it also downloads 26 MB that it needs, over the phone if there is no other internet.
- **To stop,** press **Ctrl-C** in that window. This puts the network settings back. Then tap **Stop sharing** on the
  phone and turn the hotspot off.
- **Next time** you do not download it again. Open a new window and go back to the folder. Then run the one line with
  `connect`. If you did not change the folder before the download, this takes you there:
  - Windows: `cd tether-utility-windows`, or `cd tether-utility-windows-arm64` with an ARM processor
  - Mac: `cd tether-utility-mac`
  - Linux: `cd tether-utility-linux-x64`, or `cd tether-utility-linux-arm64` with an ARM processor

## Connect another Android phone

1. On the phone that shares, do [step 2](#2-start-sharing).
2. Put the app on the other phone too. Open it and tap **Use another phone's internet**.
3. Join the first phone's hotspot, come back to the app and tap **Connect**. If Android asks to allow a VPN, tap **OK**.
4. Tap **Disconnect** when you are done.

## What it looks like

**On the phone that shares**

<table>
<tr>
<td align="center" valign="top">
<img src="docs/images/hotspot.jpg" width="220" alt="The app says: Turn on your phone's hotspot. The button opens the hotspot settings."><br>
The hotspot is still off.
</td>
<td align="center" valign="top">
<img src="docs/images/start.jpg" width="220" alt="The app says: Your phone's hotspot is on. The button says Start sharing."><br>
The hotspot is on. Tap Start sharing.
</td>
<td align="center" valign="top">
<img src="docs/images/sharing.jpg" width="220" alt="The app says: Sharing is on. It asks what the other device is, and shows the command to run on a Mac."><br>
Sharing is on. Go to your computer.
</td>
</tr>
</table>

**On the computer**

<img src="docs/images/terminal.png" width="660" alt="The terminal after the command: it asks for the admin password, finds the phone and says: Connected. Everything on this computer now uses the phone."><br>
The command finds the phone by itself.

**On the phone again**

<table>
<tr>
<td align="center" valign="top">
<img src="docs/images/connected.jpg" width="220" alt="The app says: Connected. One device."><br>
The computer is connected.
</td>
</tr>
</table>

**On another Android phone**

<table>
<tr>
<td align="center" valign="top">
<img src="docs/images/phone-join.jpg" width="220" alt="The app says: Join the other phone's hotspot. The button opens the Wi-Fi settings."><br>
Join the first phone's hotspot.
</td>
<td align="center" valign="top">
<img src="docs/images/phone-connect.jpg" width="220" alt="The app says: Use the other phone's internet. The button says Connect."><br>
Tap Connect.
</td>
<td align="center" valign="top">
<img src="docs/images/phone-connected.jpg" width="220" alt="The app says: Connected. All apps on this phone use the other phone."><br>
Every app uses the first phone.
</td>
</tr>
</table>

## Questions

**Can I add a password?** Yes. Before you start sharing, open **Advanced** in the app and turn on **Require a password**.
The other device then asks for it. Without it, everyone who has your hotspot's password can use the app.

**Is there an iPhone app?** Yes, for using a sharing phone from an iPhone. You have to
[build it yourself](docs/build.md#iphone-app), and nobody has tried it on an iPhone yet.

**What does not work?** Sharing over a USB cable, over Bluetooth or over a Wi-Fi that the phone has joined. While a
computer is connected, IPv6 is off and `ping` does not work.

**Something went wrong?** See [Troubleshooting](docs/troubleshooting.md). If the internet does not come back after a
crash or a restart, open a new window and [go back to the same folder](#on-every-system). Then run the same line with
`restore` instead of `connect`.

**Has it been tested?** Partly. On 31 December 2026 a whole Mac used the internet of one real Android phone for almost
an hour, with an earlier version of the app. Sites loaded, sometimes slowly, and we do not know why. Ctrl-C put the
Mac's network settings back. This version of the app has not been on a real phone yet. Nobody has used it on a real
Windows computer or between two real phones.
[Everything that was tested](docs/development.md#what-was-tested)

## For contributors

You only need this part if you want to change the code.

### Install Git and Go

**Windows**, in PowerShell. Git:

```powershell
winget install --id Git.Git -e --source winget
```

Go:

```powershell
winget install --id GoLang.Go -e --source winget
```

Open a new PowerShell window. Both of these must show a version:

```powershell
git --version
go version
```

**Mac**, in the Terminal. Building needs macOS 13 or newer. The ready-made download also works on macOS 12.

Git, which comes with Apple's developer tools. Click **Install** in the window that opens, and wait until it is done:

```sh
xcode-select --install
```

Go, with its own installer. It asks for your password:

```sh
curl -fL -o go.pkg "https://go.dev/dl/go1.27.5.darwin-$(uname -m | sed 's/x86_64/amd64/').pkg"
sudo installer -pkg go.pkg -target /
```

Open a new Terminal window. Both of these must show a version:

```sh
git --version
go version
```

**Linux** (Ubuntu and Debian). Git, `curl` for the next step, and a C compiler and Python for the tests:

```sh
sudo apt update
sudo apt install -y git curl build-essential python3
```

Go. The one from `apt` is often too old, so this takes it from the Go project and replaces what is in `/usr/local/go`:

```sh
curl -fL -o go.tar.gz "https://go.dev/dl/go1.27.5.linux-$(uname -m | sed 's/x86_64/amd64/;s/aarch64/arm64/').tar.gz" &&
sudo rm -rf /usr/local/go &&
sudo tar -C /usr/local -xzf go.tar.gz &&
sudo ln -sf /usr/local/go/bin/go /usr/local/go/bin/gofmt /usr/local/bin/
```

You can stay in the same window. Both of these must show a version:

```sh
git --version
go version
```

### Get the code, build and test

Mac and Linux. The third line builds the command and lists what it can do, the last one runs the tests:

```sh
git clone https://github.com/DragonUncaged/Tether-Utility.git
cd Tether-Utility
desktop/tether.sh help
scripts/test.sh
```

Windows:

```powershell
git clone https://github.com/DragonUncaged/Tether-Utility.git
cd Tether-Utility\desktop
powershell -ExecutionPolicy Bypass -File .\tether.ps1 help
go test ./...
```

### Read more

[All commands](docs/commands.md) · [Build the apps and a release](docs/build.md) · [How it works](docs/how-it-works.md) ·
[Testing and open work](docs/development.md)
