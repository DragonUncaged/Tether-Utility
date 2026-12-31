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

You need JDK 17, `adb`, and the Android SDK with platform 36, build tools 35.0.0 and NDK
28.2.13676358. The build downloads what is missing if you have accepted the SDK licences;
the NDK alone is about 1 GB. The path of the folder must not have a space in it. In the
`android` folder, on macOS and Linux:

```sh
export ANDROID_HOME=/path/to/your/android/sdk
./gradlew assembleDebug
adb install -r app/build/outputs/apk/debug/app-debug.apk
```

In PowerShell, set the path with `$env:ANDROID_HOME = "C:\path\to\your\android\sdk"` and
write `.\gradlew.bat` for `./gradlew`.

### A signed release

`./gradlew assembleRelease` in `android/` makes a smaller build without debugging. Without
a key it is `app-release-unsigned.apk`, which no phone accepts. The key is yours: nothing
in this repository creates one or contains one.

1. Once, make a key and keep it safe. Android only accepts updates signed with the same
   one, and nobody can replace it for you.

   ```sh
   keytool -genkeypair -v -keystore ~/tether-release.jks -alias tether -keyalg RSA -keysize 4096 -validity 10000
   ```

2. Say where it is, in environment variables or as the same four lines in
   `android/keystore.properties`, which git ignores:

   ```properties
   TETHER_KEYSTORE=/path/to/tether-release.jks
   TETHER_KEYSTORE_PASSWORD=...
   TETHER_KEY_ALIAS=tether
   TETHER_KEY_PASSWORD=...
   ```

3. In `android/`, run `./gradlew assembleRelease`. The result is
   `app/build/outputs/apk/release/app-release.apk`. Raise `versionCode` in
   `app/build.gradle.kts` for every release.

A phone with a debug build has to remove that first, because its key is another one.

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
