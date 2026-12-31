# Tether Utility

Use your Android phone's internet on your computer.

> Tried on one real Android phone with a Mac, for one app at a time. Not tried on Windows
> yet, or for a whole Mac. See [what was tested](docs/development.md#what-was-tested).

## 1. Put the app on your phone

You need an Android phone (8.0 or newer) and a computer with macOS, Linux, or Windows 10 or 11.

1. On the phone, open the [download page](https://github.com/DragonUncaged/Tether-Utility/releases) and download the newest `.apk` file.
2. Open the file. If Android asks, allow your browser to install apps.
3. On the computer, install [Go](https://go.dev/dl/) 1.24 or newer and download the code:

   ```sh
   git clone https://github.com/DragonUncaged/Tether-Utility.git
   ```

## 2. Start sharing on the phone

1. Turn **on** the hotspot in Android's settings. Turn Wi-Fi off, so the phone uses mobile data.
2. Open **Tether Utility** and choose **Use my phone's hotspot or current Wi-Fi**.
3. Tap **Start sharing**.

<p>
  <img src="docs/images/start.jpg" width="240" alt="Start screen. The second option, Use my phone's hotspot or current Wi-Fi, is marked.">
  <img src="docs/images/sharing.jpg" width="240" alt="Sharing is on. The screen shows the address and port.">
  <img src="docs/images/qr.jpg" width="240" alt="Further down, the QR code.">
</p>

Keep the hotspot on the whole time. Everyone who has its password can use the app.
To ask for another password as well, turn on **Require a password** under **Advanced** before you start.

## 3. Connect your computer

1. Join your phone's hotspot from the computer's Wi-Fi menu.
2. Open a terminal in the `desktop` folder and run this.

   macOS and Linux:

   ```sh
   ./tether.sh connect --mode local
   ```

   Windows, in PowerShell:

   ```powershell
   powershell -ExecutionPolicy Bypass -File .\tether.ps1 connect --mode local
   ```

   It finds the phone by itself. On a shared Wi-Fi instead of the hotspot, it asks you to compare the address.

3. When it says **Connected**, leave this window open and open a Chrome window that uses the phone.

   macOS:

   ```sh
   open -na "Google Chrome" --args --user-data-dir=/tmp/tether-chrome --proxy-server=socks5://127.0.0.1:2080
   ```

   Linux:

   ```sh
   google-chrome --user-data-dir=/tmp/tether-chrome --proxy-server=socks5://127.0.0.1:2080
   ```

   Windows:

   ```powershell
   Start-Process chrome "--user-data-dir=$env:TEMP\tether-chrome --proxy-server=socks5://127.0.0.1:2080"
   ```

4. Open any website in that window. **Data used** on the phone goes up.

Only that window uses the app. To use another app, set its SOCKS5 proxy to `127.0.0.1`, port `2080`.

### The whole computer

Leave out `--mode local`. macOS and Linux need `sudo`, and Windows needs PowerShell opened as administrator.

```sh
sudo ./tether.sh connect
```

## 4. Disconnect

Press **Ctrl-C** in the terminal, then tap **Stop sharing** on the phone.

If the internet does not work after a crash or restart, run `sudo ./tether.sh restore`. On Windows, run
`powershell -ExecutionPolicy Bypass -File .\tether.ps1 restore` as administrator.

## Build it yourself

**Android app.** Install [Android Studio](https://developer.android.com/studio), open the `android` folder and wait for
it to finish loading. Turn on USB debugging on the phone, plug it in, choose it in Android Studio, and press **Run**.

**Mac and Linux command.** Install Go, then run this in the `desktop` folder. It builds the `tether-utility` program
there and lists the commands.

```sh
./tether.sh help
```

**Windows command.** Install Go, then run this in the `desktop` folder:

```powershell
powershell -ExecutionPolicy Bypass -File .\tether.ps1 help
```

**iPhone app.** It connects an iPhone to a sharing Android phone. Nobody has built it in Xcode or tried it on an iPhone
yet. You need a Mac, an iPhone with iOS 17 or newer, a cable, and a paid
[Apple Developer Program](https://developer.apple.com/programs/) membership. A free Apple account is not enough.

1. Install [Xcode](https://apps.apple.com/app/xcode/id497799835) 16 or newer and open it once. Sign in under
   Xcode → Settings → Accounts.
2. Open `ios/TetherUtility.xcodeproj`. In the left column, open **Config → Signing**.
3. Write your team ID after `DEVELOPMENT_TEAM =`. It is on [developer.apple.com](https://developer.apple.com/account)
   under Membership details. Change `com.dragonuncaged.tetherutility` to a name of your own, such as `com.yourname.tether`.
4. Plug in the iPhone, unlock it and tap **Trust**. Turn on Settings → Privacy & Security → **Developer Mode**.
5. At the top of the window choose the **TetherUtility** scheme and your iPhone. Press **Run**.
6. If the iPhone says "Untrusted Developer", open Settings → General → **VPN & Device Management**, tap your name and
   **Trust**. Press **Run** again.

To use it, start sharing on the Android phone and join its hotspot in the iPhone's Settings. In Tether Utility tap
**Scan QR code**, and **Allow** the VPN. Everything on the iPhone then uses the phone. Tap **Disconnect** to stop.
The **Share** tab is [an experiment](docs/how-it-works.md#sharing-from-an-iphone).

[Troubleshooting](docs/troubleshooting.md) · [All commands](docs/commands.md) · [How it works](docs/how-it-works.md) · [Building and testing](docs/development.md)
