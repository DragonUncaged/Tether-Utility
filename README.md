# Tether Utility

**Your phone's internet, on your computer.**

<p>
<a href="https://github.com/DragonUncaged/Tether-Utility/releases/download/v0.1.2/tether-utility-0.1.2.apk"><img src="docs/images/step-1.svg" width="24%" alt="Step 1: install the app on your phone"></a>
<img src="docs/images/step-2.svg" width="24%" alt="Step 2: turn on the phone's hotspot">
<img src="docs/images/step-3.svg" width="24%" alt="Step 3: open the app and tap Start sharing">
<img src="docs/images/step-4.svg" width="24%" alt="Step 4: join the phone's hotspot on the computer">
</p>

**[Download the Android app](https://github.com/DragonUncaged/Tether-Utility/releases/download/v0.1.2/tether-utility-0.1.2.apk)**

### 5. Run this on the computer

You do not need Git or Go for this.

**Mac** (Linux: write `linux-x64` instead of `mac`, both times)

```sh
curl -fL https://github.com/DragonUncaged/Tether-Utility/releases/download/v0.1.2/tether-utility-mac.tar.gz | tar -xz
cd tether-utility-mac
./tether.sh connect
```

**Windows** (PowerShell)

```powershell
curl.exe -fLO https://github.com/DragonUncaged/Tether-Utility/releases/download/v0.1.2/tether-utility-windows.zip
tar.exe -xf tether-utility-windows.zip
cd tether-utility-windows
powershell -ExecutionPolicy Bypass -File .\tether.ps1 connect
```

### Done

<img src="docs/images/terminal.png" width="660" alt="The terminal says: Connected. Everything on this computer now uses the phone. Press Ctrl-C to stop.">

**Stop:** Ctrl-C. **Next time:** only the last two lines.

### In the app

<table>
<tr>
<td align="center"><img src="docs/images/hotspot.jpg" width="160" alt="The app says: Turn on your phone's hotspot."><br>Hotspot off</td>
<td align="center"><img src="docs/images/start.jpg" width="160" alt="The app says: Your phone's hotspot is on. The button says Start sharing."><br>Hotspot on</td>
<td align="center"><img src="docs/images/sharing.jpg" width="160" alt="The app says: Sharing is on."><br>Sharing</td>
<td align="center"><img src="docs/images/connected.jpg" width="160" alt="The app says: Connected. One device."><br>Connected</td>
</tr>
</table>

### More

<details>
<summary><b>Connect another Android phone</b></summary>

<br>

Put the app on that phone too. Open it and tap **Use another phone's internet**.

<table>
<tr>
<td align="center"><img src="docs/images/phone-join.jpg" width="160" alt="The app says: Join the other phone's hotspot."><br>1. Join the hotspot</td>
<td align="center"><img src="docs/images/phone-connect.jpg" width="160" alt="The app says: Use the other phone's internet. The button says Connect."><br>2. Tap Connect</td>
<td align="center"><img src="docs/images/phone-connected.jpg" width="160" alt="The app says: Connected."><br>3. Done</td>
</tr>
</table>

</details>

<details>
<summary><b>Build the iPhone app</b> (on a Mac)</summary>

<br>

With it, an iPhone can use the Android phone's internet. It can also share its own, but that is [an experiment](docs/how-it-works.md#sharing-from-an-iphone), because Apple does not support it.

<p>
<img src="docs/images/iphone-1.svg" width="24%" alt="Step 1: add your Apple team ID">
<img src="docs/images/iphone-2.svg" width="24%" alt="Step 2: plug in the iPhone and tap Trust">
<img src="docs/images/iphone-3.svg" width="24%" alt="Step 3: press Run in Xcode">
</p>

**You need** [Xcode](https://apps.apple.com/app/xcode/id497799835) and a paid [Apple Developer](https://developer.apple.com/programs/) account. A free one is not enough.

**1.** Run this, with your team ID instead of `ABCDE12345` and your name instead of `yourname`. The team ID is on [developer.apple.com](https://developer.apple.com/account) under **Membership details**.

```sh
git clone https://github.com/DragonUncaged/Tether-Utility.git
cd Tether-Utility/ios
printf 'DEVELOPMENT_TEAM = ABCDE12345\nAPP_BUNDLE_ID = com.yourname.tether\n' > Config/Signing.local.xcconfig
open TetherUtility.xcodeproj
```

**2.** Plug in the iPhone and tap **Trust**. On the iPhone, turn on Settings → Privacy & Security → **Developer Mode**.

**3.** In Xcode, sign in under Settings → **Accounts**. Choose your iPhone at the top and press **Run**.

If something does not work, [open an issue](https://github.com/DragonUncaged/Tether-Utility/issues) or send a pull request. [More about it](docs/build.md#iphone-app)

</details>

<details>
<summary><b>Not working?</b></summary>

<br>

| Problem | Do this |
|---|---|
| The phone is on Wi-Fi | Turn its Wi-Fi off, then the hotspot on |
| The download fails on the hotspot | Use other internet for it. Then join the hotspot and run the last two lines |
| The computer has an ARM processor | Linux: `linux-arm64` instead of `mac`. Windows: `windows-arm64` instead of `windows`. Every Mac uses `mac` |
| No internet after a crash | Run the last two lines, with `restore` instead of `connect` |
| Something else | [Troubleshooting](docs/troubleshooting.md), or [open an issue](https://github.com/DragonUncaged/Tether-Utility/issues) |

</details>

<details>
<summary><b>Good to know</b></summary>

<br>

- It asks for your computer's password, or **Yes** on Windows, because it changes the network settings. Ctrl-C puts them back.
- The first time, it downloads 26 MB more.
- To start and stop without opening the app, add **Share internet** to Android's quick settings.
- To add a login, open **Advanced** in the app and turn on **Require a password**.
- This is an early version. So far one Mac used one real phone, with an earlier version of the app, and nobody has tried a real Windows computer. [What was tested](docs/development.md#what-was-tested)
- It needs Android 8, and Windows 10, macOS 13 or Linux.

</details>

<details>
<summary><b>Build the computer program</b> (needs Git and Go)</summary>

<br>

**Mac and Linux**

```sh
git clone https://github.com/DragonUncaged/Tether-Utility.git
cd Tether-Utility/desktop
./tether.sh connect
```

**Windows** (PowerShell)

```powershell
git clone https://github.com/DragonUncaged/Tether-Utility.git
cd Tether-Utility\desktop
powershell -ExecutionPolicy Bypass -File .\tether.ps1 connect
```

<details>
<summary><b>Install Git and Go</b> (skip this if you have them)</summary>

<br>

To see if you have them, run `git --version` and `go version`. Go has to be 1.24 or newer.

Get them from the official pages, **[Git](https://git-scm.com/downloads)** and **[Go](https://go.dev/dl/)**, or paste this. Then open a new terminal.

**Mac**

```sh
xcode-select --install
curl -fL -o go.pkg "https://go.dev/dl/go1.27.5.darwin-$(uname -m | sed 's/x86_64/amd64/').pkg"
sudo installer -pkg go.pkg -target /
```

**Linux** (Ubuntu and Debian)

```sh
sudo apt update && sudo apt install -y git curl
curl -fL -o go.tar.gz "https://go.dev/dl/go1.27.5.linux-$(uname -m | sed 's/x86_64/amd64/;s/aarch64/arm64/').tar.gz" &&
sudo rm -rf /usr/local/go &&
sudo tar -C /usr/local -xzf go.tar.gz &&
sudo ln -sf /usr/local/go/bin/go /usr/local/bin/
```

**Windows** (PowerShell)

```powershell
winget install --id Git.Git -e --source winget
winget install --id GoLang.Go -e --source winget
```

</details>

</details>

**For developers:** [Commands](docs/commands.md) · [Build](docs/build.md) · [How it works](docs/how-it-works.md) · [Testing](docs/development.md)
