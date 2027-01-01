#!/bin/sh
# Tests the Android app on emulators of its own: one phone uses the internet of
# another one, and one shares without the app on the screen. Needs Go, a JDK 17
# and ANDROID_HOME with the emulator and the system image below. The emulators
# live in a temporary folder and are gone afterwards; ones that are running
# already are left alone.
#
#   scripts/test-android-emulator.sh             the debug build
#   scripts/test-android-emulator.sh app.apk     this file, for example a release
#
# TETHER_E2E_SHOTS=folder keeps screenshots there. TESTS=TestAndroidConnect,
# TESTS=TestAndroidPhones or TESTS=TestAndroidBackground runs only one of the three.
# ABI and API choose another image.
set -eu
cd "$(dirname "$0")/.."

: "${ANDROID_HOME:?Set ANDROID_HOME to your Android SDK.}"
export ANDROID_HOME
case $(uname -m) in arm64 | aarch64) abi=arm64-v8a ;; *) abi=x86_64 ;; esac
image="system-images;android-${API:-35};google_apis;${ABI:-$abi}"
[ -d "$ANDROID_HOME/$(echo "$image" | tr ';' /)" ] || {
    echo "Install the system image first: sdkmanager \"$image\"" >&2
    exit 1
}
avdmanager=$(find "$ANDROID_HOME/cmdline-tools" -name avdmanager -type f | head -1)
adb=$ANDROID_HOME/platform-tools/adb

apk=${1:-}
if [ -z "$apk" ]; then
    (cd android && ./gradlew --console=plain -q assembleDebug)
    apk=android/app/build/outputs/apk/debug/app-debug.apk
fi
TETHER_APK=$(cd "$(dirname "$apk")" && pwd)/$(basename "$apk")
export TETHER_APK

work=$(mktemp -d)
export ANDROID_AVD_HOME="$work/avd"
mkdir "$ANDROID_AVD_HOME"
emulators=
cleanup() {
    for pid in $emulators; do kill "$pid" 2>/dev/null || true; done
    wait
    rm -rf "$work"
}
trap cleanup EXIT
trap 'exit 1' INT TERM

# The two are linked, so each one sees the other one's Wi-Fi.
start() { # name, port, more options
    name=$1 port=$2
    shift 2
    if "$adb" devices | grep -q "^emulator-$port"; then
        echo "emulator-$port is running already. Close it first." >&2
        exit 1
    fi
    echo no | "$avdmanager" create avd -n "$name" -k "$image" -d pixel_6 >/dev/null 2>&1
    {
        echo "hw.ramSize=2048"
        echo "hw.cpu.ncore=2"
        echo "disk.dataPartition.size=3G"
        echo "hw.keyboard=yes"
        echo "hw.camera.back=virtualscene"
    } >>"$ANDROID_AVD_HOME/$name.avd/config.ini"
    "$ANDROID_HOME/emulator/emulator" -avd "$name" -port "$port" -no-window -no-audio -no-boot-anim \
        -no-snapshot -no-metrics -gpu swiftshader_indirect "$@" >"$work/$name.log" 2>&1 &
    emulators="$emulators $!"
}
start tether-e2e-share 5580 -wifi-server-port 5590
start tether-e2e-connect 5584 -wifi-client-port 5590
check_running() { # an emulator that quits, for example for lack of disk space, does not come back
    for pid in $emulators; do
        kill -0 "$pid" 2>/dev/null || {
            echo "An emulator has quit:" >&2
            tail -n 5 "$work"/*.log >&2
            exit 1
        }
    done
}
for port in 5580 5584; do
    tries=0
    until [ "$("$adb" -s "emulator-$port" shell getprop sys.boot_completed 2>/dev/null)" = 1 ]; do
        check_running
        tries=$((tries + 1))
        [ $tries -lt 150 ] || {
            echo "emulator-$port did not start:" >&2
            tail -n 5 "$work"/*.log >&2
            exit 1
        }
        sleep 2
    done
done

# Mobile data comes up to a minute after that, and now and then not at all. Android 15
# does not notice that the settings of the SIM are loaded if it finishes starting
# meanwhile, and then never picks that SIM for mobile data.
wait_for() { # port, a pattern, and the command of the phone that prints it once it is ready
    tries=0
    until "$adb" -s "emulator-$1" shell "$3" 2>/dev/null | grep -qE "$2"; do
        check_running
        tries=$((tries + 1))
        [ $tries -lt 60 ] || return 1
        sleep 2
    done
}
mobile_data() { # port; the same check as needMobileData in desktop/e2e
    wait_for "$1" 'NetworkAgentInfo.*(MOBILE|CELLULAR).*CONNECTED' 'dumpsys connectivity'
}
for port in 5580 5584; do
    mobile_data $port && continue
    echo "emulator-$port has no mobile data. Turning airplane mode on and off, which loads its SIM again." >&2
    # shellcheck disable=SC2016 # for the shell of the emulator
    "$adb" -s "emulator-$port" shell 'cmd connectivity airplane-mode enable
        for i in $(seq 30); do [ "$(getprop gsm.sim.state)" = NOT_READY ] && break; sleep 1; done
        cmd connectivity airplane-mode disable' >&2 || true
    mobile_data $port || {
        echo "emulator-$port still has no mobile data, which the tests need." >&2
        exit 1
    }
done

# Now and then the Wi-Fi gets an address but no route, so nothing can leave through it.
# Android gives such a network up for good, until it is forgotten and joined again. This
# comes last, because airplane mode turns the Wi-Fi off too. Only one phone needs it.
wifi_route() { # turns it on as well, which it is not always after the first start
    wait_for 5584 '^default via 10\.0\.2\.2 dev wlan0' 'svc wifi enable; ip route show table all'
}
wifi_route || {
    echo "emulator-5584 has a Wi-Fi without a route. Joining it again." >&2
    # shellcheck disable=SC2016 # for the shell of the emulator
    "$adb" -s emulator-5584 shell 'for id in $(cmd wifi list-networks | grep -oE "^[0-9]+" | sort -u); do
            cmd wifi forget-network $id
        done
        cmd wifi connect-network AndroidWifi open' >&2 || true
    wifi_route || {
        echo "emulator-5584 still has no route through its Wi-Fi, which the tests need." >&2
        exit 1
    }
}

cd desktop
export TETHER_E2E=android TETHER_ANDROID=emulator-5584 TETHER_ANDROID_SHARER=emulator-5580
go test -count=1 -v -timeout 20m -run "${TESTS:-TestAndroid}" ./e2e || {
    status=$?
    echo "The emulators' own messages:" >&2
    grep -v 'more than one emulator' "$work"/*.log | tail -n 40 >&2
    exit $status
}
