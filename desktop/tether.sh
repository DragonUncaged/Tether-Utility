#!/bin/sh
# Starts the Tether Utility command on macOS and Linux. Run "tether.sh help".
#
# This script only finds the program and passes everything on to it. It uses the
# "tether-utility" next to it, or builds that when Go is installed.
set -eu

here=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
bin="$here/tether-utility"

outdated() {
    [ ! -x "$bin" ] || [ -n "$(find "$here" \( -name '*.go' -o -name go.mod \) -newer "$bin" 2>/dev/null)" ]
}

if [ -f "$here/go.mod" ] && outdated; then
    if [ -n "${SUDO_USER:-}" ]; then
        # Building as root would leave root's files in your folders.
        [ -x "$bin" ] || {
            echo "Tether Utility is not built yet. Run this once without sudo first:" >&2
            echo "  $0 help" >&2
            exit 1
        }
        echo "Note: the source is newer than the program. Run \"$0 help\" without sudo to rebuild it." >&2
    elif command -v go >/dev/null 2>&1; then
        echo "Building Tether Utility..." >&2
        (cd "$here" && go build -trimpath -o "$bin" ./cmd/tether-utility) || {
            echo "The build failed. If this computer has no internet now, connect it to a network that has," >&2
            echo "run this once, and then join the phone's hotspot again:" >&2
            echo "  $0 help" >&2
            exit 1
        }
    fi
fi

if [ ! -x "$bin" ]; then
    echo "There is no tether-utility next to this script, and Go is not installed to build it." >&2
    echo "Install Go from https://go.dev/dl/ and run this again." >&2
    exit 1
fi

exec "$bin" "$@"
