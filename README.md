# Tether Utility

Use your Android phone's internet on your computer or on another Android phone.

> Not tried yet on a real phone with mobile data, or for a whole Mac or Windows PC.
> See [what was tested](docs/development.md#what-was-tested).

## You need

- an Android phone, version 8.0 or newer
- a computer with macOS, Linux, or Windows 10 or 11
- [Go](https://go.dev/dl/) 1.24 or newer on the computer
- [Android Studio](https://developer.android.com/studio), only to put the app on the phone

Download the code while the computer still has internet:

```sh
git clone https://github.com/DragonUncaged/Tether-Utility.git
```

## 1. Put the app on your phone

You do this once. Turn on USB debugging on the phone, plug it in, and run this in the
`android` folder:

```sh
export ANDROID_HOME=/path/to/your/android/sdk
./gradlew assembleDebug
adb install -r app/build/outputs/apk/debug/app-debug.apk
```

Android Studio shows the SDK path under Settings → Android SDK.

## 2. Start sharing on the phone

1. Open **Tether Utility** and choose **Create a hotspot**.
2. Tap **Start sharing** and allow the permission.
3. Leave the screen open. It shows the Wi-Fi name and password, and the address, port,
   username and password you type on the computer.

The username and password are new every time you start sharing.

## 3. Connect the computer

### macOS and Linux

1. In the `desktop` folder, run this once while you still have internet:

   ```sh
   ./tether.sh help
   ```

2. Join the phone's Wi-Fi.
3. Connect, and type in what the phone shows:

   ```sh
   sudo ./tether.sh connect
   ```

### Windows

1. Open PowerShell with "Run as administrator" and go to the `desktop` folder. Run this
   once while you still have internet:

   ```powershell
   powershell -ExecutionPolicy Bypass -File .\tether.ps1 help
   ```

2. Join the phone's Wi-Fi.
3. Connect, and type in what the phone shows:

   ```powershell
   powershell -ExecutionPolicy Bypass -File .\tether.ps1 connect
   ```

Your whole computer now uses the phone. Press **Ctrl-C** to disconnect, then tap
**Stop sharing** on the phone.

## Connect another Android phone

1. Put the app on that phone too, as in step 1.
2. Open it, choose **Connect** and tap **Scan QR code**. The code is at the bottom of
   the sharing phone's screen.
3. Tap **Connect**. Allow the Wi-Fi and the VPN when Android asks.

Everything on that phone now uses the sharing phone. Tap **Disconnect** when you are done.

## Use the phone for one app only

This needs no admin rights and leaves your network settings alone. On Windows, add
`--mode local` to the `connect` command above.

```sh
./tether.sh connect --mode local
```

Then set the app's proxy to `127.0.0.1`, port `2080`. In Firefox, open Settings →
Network Settings → Manual proxy configuration, fill in SOCKS Host, and choose SOCKS v5
and "Proxy DNS when using SOCKS v5".

## If something goes wrong

| Problem | Do this |
|---|---|
| The app cannot create a hotspot | Turn off Wi-Fi on the phone. If it still fails, turn on the phone's own hotspot and choose **Use my phone's hotspot or current Wi-Fi**. |
| "The phone does not answer" | Check that sharing is on and the computer is on the phone's Wi-Fi. |
| "The phone refused the username or password" | Type them again from the phone. They change every time. |
| The other phone does not join the Wi-Fi | Join it in Android's Wi-Fi settings, go back to the app and tap **Connect**. |
| No internet after a crash or restart | macOS and Linux: `sudo ./tether.sh restore`. Windows: the `connect` command above with `restore` in place of `connect`. |

[More troubleshooting](docs/troubleshooting.md)

## More

- [All commands](docs/commands.md)
- [How it works, security and licences](docs/how-it-works.md)
- [Building, testing and what is left to do](docs/development.md)

Your carrier's rules on sharing data still apply.
