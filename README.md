# Tether Utility

Use your Android phone's internet on your computer or on another Android phone.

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
  <img src="docs/images/sharing.jpg" width="240" alt="Sharing is on. The screen shows the address, port, username and password.">
  <img src="docs/images/qr.jpg" width="240" alt="Further down, the QR code with the same details.">
</p>

Keep the hotspot on the whole time. The username and password change every time you start sharing.
The QR code holds them too, so do not post a picture of it.

## 3. Connect your computer

1. Join your phone's hotspot from the computer's Wi-Fi menu.
2. Open a terminal in the `desktop` folder and run this, with the address shown on the phone.

   macOS and Linux:

   ```sh
   ./tether.sh connect --mode local --host ADDRESS
   ```

   Windows, in PowerShell:

   ```powershell
   powershell -ExecutionPolicy Bypass -File .\tether.ps1 connect --mode local --host ADDRESS
   ```

3. Type the username and password shown on the phone. Leave this window open.
4. When it says **Connected**, open a Chrome window that uses the phone.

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

5. Open any website in that window. **Data used** on the phone goes up.

Only that window uses the app. To use another app, set its SOCKS5 proxy to `127.0.0.1`, port `2080`.

### The whole computer

Leave out `--mode local`. macOS and Linux need `sudo`, and Windows needs PowerShell opened as administrator.

```sh
sudo ./tether.sh connect --host ADDRESS
```

### Another Android phone

1. Put the app on that phone too, as in step 1. Open it and choose **Connect**.
2. Tap **Scan QR code** and scan the code from the bottom of the sharing phone's screen.
3. If you use the phone's own hotspot, join it in the Wi-Fi settings first.
4. Tap **Connect** and allow the VPN when Android asks.

Everything on that phone now uses the sharing phone. Tap **Disconnect** to stop.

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

**iPhone app.** Not ready to build yet.

[Troubleshooting](docs/troubleshooting.md) · [All commands](docs/commands.md) · [How it works](docs/how-it-works.md) · [Building and testing](docs/development.md)
