#!/bin/sh
# Runs every check that is safe on any macOS or Linux computer. None of them
# changes a network setting. The suites do not depend on each other, so they run
# side by side. A missing tool skips its suite and says so.
#
#   scripts/test.sh            everything
#   scripts/test.sh go shell   only the suites named here
#
# shellcheck disable=SC2329 # the suites are called by name, further down
set -eu
cd "$(dirname "$0")/.."

logs=$(mktemp -d)
trap 'rm -rf "$logs"' EXIT

skip() { echo "$*" >"$logs/$suite.skip"; }

suite_go() {
    cd desktop
    unformatted=$(gofmt -l .)
    [ -z "$unformatted" ] || { echo "not formatted: $unformatted"; return 1; }
    go test -race ./...
}
suite_vet() {
    cd desktop
    for os in linux darwin windows; do
        echo "go vet for $os"
        GOOS=$os go vet ./...
    done
    cd cmd/tether-utility-gui && go vet .
}
suite_e2e() {
    cd desktop
    TETHER_E2E=local go test -count=1 -v ./e2e
}
suite_shell() {
    command -v shellcheck >/dev/null || { skip "shellcheck is not installed"; return; }
    shellcheck desktop/tether.sh ios/engine/build.sh scripts/*.sh
}
suite_readme() { scripts/check-readme.py; }
suite_android() {
    [ -n "${ANDROID_HOME:-}" ] || [ -f android/local.properties ] || { skip "ANDROID_HOME is not set"; return; }
    cd android
    # One run for all of it: Gradle works on independent parts side by side, and
    # two runs in the same folder would only wait for each other.
    ./gradlew --console=plain testDebugUnitTest lintDebug assembleDebug assembleRelease
    ../scripts/check-apk.py app/build/outputs/apk/debug/*.apk app/build/outputs/apk/release/*.apk
}

# The iPhone app's package, on this Mac: the real tunnel engine included, the app
# itself not. That needs Xcode; see docs/development.md.
suite_ios() {
    [ "$(uname)" = Darwin ] || { skip "needs a Mac"; return; }
    built=$PWD/ios/build/tests
    ios/engine/build.sh "$built/engine" macosx "$(uname -m)" & engine=$!
    (cd desktop && go build -o "$built/testphone" ./e2e/testphone)
    wait "$engine"
    export TETHER_ENGINE="$built/engine" TETHER_TESTPHONE="$built/testphone"
    # Without Xcode, Swift does not find its own testing plugin.
    plugins=$(xcode-select -p)/usr/lib/swift/host/plugins/testing
    if [ -d "$plugins" ]; then set -- -Xswiftc -plugin-path -Xswiftc "$plugins"; else set --; fi
    swift test --package-path ios/TetherKit "$@"
}

[ $# -gt 0 ] || set -- go vet e2e shell readme android ios
for suite in "$@"; do
    # "if" would switch off "set -e" inside the suite.
    (
        set +e
        (set -e; "suite_$suite") >"$logs/$suite.log" 2>&1
        echo $? >"$logs/$suite.exit"
    ) &
done
wait

failed=0
for suite in "$@"; do
    if [ -f "$logs/$suite.skip" ]; then
        echo "SKIP $suite: $(cat "$logs/$suite.skip")"
    elif [ "$(cat "$logs/$suite.exit")" = 0 ]; then
        echo "ok   $suite"
    else
        failed=1
        echo "FAIL $suite"
        sed 's/^/     /' "$logs/$suite.log"
    fi
done
exit $failed
