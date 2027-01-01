# Build it yourself

You need this only to change something, for the iPhone app, or to make a release. To use the Android app and the command,
follow the [README](../README.md): both are ready to download.

## Git and Go

You need Git for everything here, and Go 1.24 or newer for the command.

### Windows

In PowerShell:

```powershell
winget install --id Git.Git -e --source winget
winget install --id GoLang.Go -e --source winget
```

Open a new PowerShell window. Both of these must show a version:

```powershell
git --version
go version
```

### Mac

In the Terminal. Building needs macOS 13 or newer. The first line gets Git, which comes with Apple's developer tools: click
**Install** in the window that opens, and wait until it is done. The others get Go, with its own installer. It asks for
your password:

```sh
xcode-select --install
curl -fL -o go.pkg "https://go.dev/dl/go1.27.5.darwin-$(uname -m | sed 's/x86_64/amd64/').pkg"
sudo installer -pkg go.pkg -target /
```

Open a new Terminal window. Both of these must show a version:

```sh
git --version
go version
```

### Linux

On Ubuntu and Debian. The Go from `apt` is often too old, so this takes it from the Go project and replaces what is in
`/usr/local/go`:

```sh
sudo apt update && sudo apt install -y git curl
curl -fL -o go.tar.gz "https://go.dev/dl/go1.27.5.linux-$(uname -m | sed 's/x86_64/amd64/;s/aarch64/arm64/').tar.gz" &&
sudo rm -rf /usr/local/go &&
sudo tar -C /usr/local -xzf go.tar.gz &&
sudo ln -sf /usr/local/go/bin/go /usr/local/bin/
```

You can stay in the same window. Both of these must show a version:

```sh
git --version
go version
```

[The tests](development.md#testing) also need a C compiler, Python and `gofmt`:

```sh
sudo apt install -y build-essential python3
sudo ln -sf /usr/local/go/bin/gofmt /usr/local/bin/
```

On other kinds of Linux, install the same things with their own command. On Fedora that is
`sudo dnf install git curl gcc python3`. The commands for Go are the same.

## The code

```sh
git clone https://github.com/DragonUncaged/Tether-Utility.git
```

## Android app

1. Install [Android Studio](https://developer.android.com/studio), open the `android` folder and wait for it to finish
   loading.
2. In the SDK Manager, on the tab **SDK Tools**, turn on **Show Package Details** and install **NDK (Side by side)**
   28.2.13676358, about 1 GB.
3. Turn on USB debugging on the phone and plug it in.
4. Choose the phone in Android Studio and press **Run**.

### Without Android Studio

You need JDK 17, `adb`, and the Android SDK with platform 36, build tools 35.0.0 and NDK
28.2.13676358. If you have accepted the SDK licences, the build downloads the platform and
the build tools when they are missing, but not the NDK. That is about 1 GB, and `sdkmanager`
installs it. The path of the folder must not have a space in it. In the `android` folder, on
macOS and Linux:

```sh
export ANDROID_HOME=/path/to/your/android/sdk
"$ANDROID_HOME/cmdline-tools/latest/bin/sdkmanager" "ndk;28.2.13676358"
./gradlew assembleDebug
adb install -r app/build/outputs/apk/debug/app-debug.apk
```

In PowerShell, set the path with `$env:ANDROID_HOME = "C:\path\to\your\android\sdk"`, start
the second line with `& "$env:ANDROID_HOME\cmdline-tools\latest\bin\sdkmanager.bat"` and write
`.\gradlew.bat` for `./gradlew`.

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

A phone with a build that has another key has to remove that first.

## Mac and Linux command

With [Go](#git-and-go) installed, run this in the `desktop` folder. It builds the `tether-utility` program there and lists
the commands. The first build needs an internet connection that is not the phone's hotspot: Go downloads two packages, and
the command that could use the phone does not exist yet. After a change to the source, the script builds it again.

```sh
./tether.sh help
```

## Windows command

With [Go](#git-and-go) installed, run this in the `desktop` folder. The rest is as on a Mac.

```powershell
powershell -ExecutionPolicy Bypass -File .\tether.ps1 help
```

## Make a release

This needs a Mac with Go, Git, Python 3, the Xcode Command Line Tools, and what
[the Android app needs](#without-android-studio). The example is version 0.1.2.

1. In `android/app/build.gradle.kts`, set `versionName` and raise `versionCode`. In `README.md`, write the version into the
   four download links: two for the app, one for the Mac and one for Windows. This compares only the links in the README
   with each other, not with the version of the app:

   ```sh
   scripts/check-readme.py
   ```

   Merge this into `main` first, and publish soon after: until then the new links lead nowhere.
2. Take the merged `main`, with nothing changed in it. The app and the packages both come from this one commit:

   ```sh
   git checkout main
   git pull --ff-only
   git status --short
   ```

   The last command must show nothing. If it lists files, stop and put them away first. Then build the app and look for paths
   of your computer in it. For the key, set the four variables of [a signed release](#a-signed-release) in this terminal
   first. Without them the file is called `app-release-unsigned.apk`, and the next command stops:

   ```sh
   (cd android && ./gradlew assembleRelease)
   scripts/check-apk.py android/app/build/outputs/apk/release/app-release.apk
   ```

   This shows the `versionCode` and `versionName` of the app you built. They must be the ones from step 1, and `versionName`
   the version in the links:

   ```sh
   "$ANDROID_HOME/build-tools/35.0.0/aapt2" dump badging android/app/build/outputs/apk/release/app-release.apk | head -1
   ```

   Android installs an update only if it has the same key as the version before, so always use the same one. All versions
   so far have the debug key of the computer that built 0.1.0. Its alias is `androiddebugkey`, and both passwords are
   `android`, as for every debug key. Keep that file safe and out of this repository. To see that the key is the same,
   compare what this shows for the new file and for the last version:

   ```sh
   "$ANDROID_HOME/build-tools/35.0.0/apksigner" verify --print-certs android/app/build/outputs/apk/release/app-release.apk
   ```

   This build is shrunk: what the build finds unused is not in it, and that can go wrong. So
   [test this very file](development.md#testing) on emulators, not the debug build:

   ```sh
   scripts/test-android-emulator.sh android/app/build/outputs/apk/release/app-release.apk
   ```

3. Build the packages for the computers, and try the one for your Mac as the README tells people to:

   ```sh
   scripts/package.sh
   scripts/check-readme.py --run dist
   ```

   They are in `dist/`, with `SHA256SUMS`. The script takes one fixed version of Go, which Go downloads by itself, so the same
   commit gives the same files again. It stops if a file contains a path of your computer.
4. Add the app under the name that the README links to, and its hash:

   ```sh
   cp android/app/build/outputs/apk/release/app-release.apk dist/tether-utility-0.1.2.apk
   (cd dist && shasum -a 256 tether-utility-* >SHA256SUMS)
   ```

5. Publish the app and the packages together, once. This is public at once. The tag has a `v`:

   ```sh
   gh release create v0.1.2 --target "$(git rev-parse HEAD)" --latest --title "Tether Utility 0.1.2" dist/*
   ```

   `--prerelease` instead of `--latest` is for a build that people should not take by default, because then GitHub does not show it on the repository page.

6. Follow the README once with the real links, on every system you have.

The names of the packages have no version in them, so that only the links change. Each one holds the script, the program and
`LICENCES.txt`, with the licences of Go and of the Go packages in the program. The programs are not signed by Apple or
Microsoft. `curl` and `tar` do not mark files as downloaded, so macOS and Windows start them without a question. A browser does
mark them: see [Troubleshooting](troubleshooting.md).

To check a download, compare the line of `shasum -a 256 FILE` (Mac), `sha256sum FILE` (Linux) or `Get-FileHash FILE` (Windows)
with `SHA256SUMS` on the [download page](https://github.com/DragonUncaged/Tether-Utility/releases).

## iPhone app

It connects an iPhone to a sharing Android phone. GitHub builds it with Xcode for every change. You need a Mac, an
iPhone with iOS 17 or newer, a cable, and a paid
[Apple Developer Program](https://developer.apple.com/programs/) membership. A free Apple account is not enough.

1. Install [Xcode](https://apps.apple.com/app/xcode/id497799835) 16 or newer and open it once. Sign in under
   Xcode → Settings → Accounts.
2. Get [the code](#the-code). In its `ios` folder, run this with your team ID instead of `ABCDE12345` and a name of your
   own instead of `yourname`. The team ID is on [developer.apple.com](https://developer.apple.com/account) under
   **Membership details**:

   ```sh
   printf 'DEVELOPMENT_TEAM = ABCDE12345\nAPP_BUNDLE_ID = com.yourname.tether\n' > Config/Signing.local.xcconfig
   ```

   This makes the file `ios/Config/Signing.local.xcconfig`, which git ignores. To change something later, edit that file.
3. Open the project, `ios/TetherUtility.xcodeproj`:

   ```sh
   open TetherUtility.xcodeproj
   ```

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
