# Tether Utility

Use your Android phone's internet on your computer.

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
| No internet after a crash or restart | macOS and Linux: `sudo ./tether.sh restore`. Windows: the `connect` command above with `restore` in place of `connect`. |

[More troubleshooting](docs/troubleshooting.md)

## Build it yourself

**iPhone app.** It connects an iPhone to a sharing Android phone. It has not been built in Xcode or
tried on an iPhone yet. You need a Mac, an iPhone with iOS 17 or newer and a cable, and a paid
[Apple Developer Program](https://developer.apple.com/programs/) membership. A free Apple account is
not enough.

1. Install [Xcode](https://apps.apple.com/app/xcode/id497799835) 16 or newer. Open it once and let it
   install iOS support. Sign in under Xcode → Settings → Accounts.
2. Download the code and open the project:

   ```sh
   git clone https://github.com/DragonUncaged/Tether-Utility.git
   open Tether-Utility/ios/TetherUtility.xcodeproj
   ```

3. In Xcode's left column, open **Config → Signing**. Write your team ID after `DEVELOPMENT_TEAM =`.
   It is on [developer.apple.com](https://developer.apple.com/account) under Membership details.
4. In the same file, change `com.dragonuncaged.tetherutility` to a name of your own, such as
   `com.yourname.tether`.
5. Plug in the iPhone, unlock it and tap **Trust**. Turn on Settings → Privacy & Security →
   **Developer Mode**. The iPhone restarts.
6. At the top of the Xcode window choose the **TetherUtility** scheme and your iPhone. Press **Run** (▶).
   The first build downloads and builds the tunnel engine by itself.
7. If the iPhone says "Untrusted Developer", open Settings → General → **VPN & Device Management**,
   tap your name, and tap **Trust**. Press **Run** again.

To use it, start sharing on the Android phone. On the iPhone tap **Scan QR code**, then **Join**, and
**Allow** for the VPN. All of the iPhone's traffic now goes through the phone. Tap **Disconnect** to stop.

The **Share** tab, for sharing the iPhone's own connection, is
[an experiment](docs/how-it-works.md#sharing-from-an-iphone).

## More

- [All commands](docs/commands.md)
- [How it works, security and licences](docs/how-it-works.md)
- [Building, testing and what is left to do](docs/development.md)

Your carrier's rules on sharing data still apply.
