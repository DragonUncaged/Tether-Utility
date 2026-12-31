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

Not ready to build yet.
