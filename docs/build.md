# Build it yourself

First download the code:

```sh
git clone https://github.com/DragonUncaged/Tether-Utility.git
```

## Android app

1. Install [Android Studio](https://developer.android.com/studio), open the `android` folder and wait for it to finish
   loading.
2. Turn on USB debugging on the phone and plug it in.
3. Choose the phone in Android Studio and press **Run**.

### Without Android Studio

You need JDK 17, `adb`, and the Android SDK with platform 36 and build tools 35.0.0. In
the `android` folder, on macOS and Linux:

```sh
export ANDROID_HOME=/path/to/your/android/sdk
./gradlew assembleDebug
adb install -r app/build/outputs/apk/debug/app-debug.apk
```

In PowerShell, set the path with `$env:ANDROID_HOME = "C:\path\to\your\android\sdk"` and
write `.\gradlew.bat` for `./gradlew`.

## Mac and Linux command

Install [Go](https://go.dev/dl/) 1.24 or newer. Run this in the `desktop` folder. It builds the `tether-utility` program
there and lists the commands. The first build needs an internet connection.

```sh
./tether.sh help
```

## Windows command

Install [Go](https://go.dev/dl/) 1.24 or newer. Run this in the `desktop` folder:

```powershell
powershell -ExecutionPolicy Bypass -File .\tether.ps1 help
```

## iPhone app

It connects an iPhone to a sharing Android phone. GitHub builds it with Xcode for every change, but nobody has tried it
on an iPhone yet, so expect problems. You need a Mac, an iPhone with iOS 17 or newer, a cable, and a paid
[Apple Developer Program](https://developer.apple.com/programs/) membership. A free Apple account is not enough.

1. Install [Xcode](https://apps.apple.com/app/xcode/id497799835) 16 or newer and open it once. Sign in under
   Xcode → Settings → Accounts.
2. Open `ios/TetherUtility.xcodeproj`. In the left column, open **Config → Signing**.
3. Write your team ID after `DEVELOPMENT_TEAM =`. It is on [developer.apple.com](https://developer.apple.com/account)
   under Membership details. Change `com.dragonuncaged.tetherutility` to a name of your own, such as `com.yourname.tether`.
4. Plug in the iPhone, unlock it and tap **Trust**. Turn on Settings → Privacy & Security → **Developer Mode**.
5. At the top of the window choose the **TetherUtility** scheme and your iPhone. Press **Run**. The first build needs an
   internet connection.
6. If the iPhone says "Untrusted Developer", open Settings → General → **VPN & Device Management**, tap your name and
   **Trust**. Press **Run** again.

### Using it

1. On the Android phone, turn on the hotspot and start sharing.
2. On the iPhone, open Settings → Wi-Fi and join that hotspot.
3. Open Tether Utility on the iPhone, tap **Connect**, and **Allow** the VPN.

Everything on the iPhone then uses the Android phone's internet. Tap **Disconnect** to stop.
The **Share** tab is [an experiment](how-it-works.md#sharing-from-an-iphone).
More about building and signing is in [Testing and what is left to do](development.md#the-iphone-app).
