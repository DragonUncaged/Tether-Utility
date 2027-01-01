#!/bin/sh
# Starts the Tether Utility command on macOS and Linux. Run "tether.sh help".
#
# This script only finds the program and passes everything on to it, with admin
# rights if it needs them. It uses the "tether-utility" next to it, or builds that
# when Go is installed.
set -eu

here=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
bin="$here/tether-utility"

outdated() {
    [ ! -x "$bin" ] || [ -n "$(find "$here" \( -name '*.go' -o -name go.mod \) -newer "$bin" 2>/dev/null)" ]
}

# Building as root would leave root's files in somebody's folders.
not_my_folder() {
    [ "$(id -u)" = 0 ] && { [ -n "${SUDO_USER:-}" ] || [ -z "$(find "$here" -prune -user 0)" ]; }
}

if [ -f "$here/go.mod" ] && outdated; then
    if not_my_folder; then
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

if [ ! -x "$bin" ] && [ ! -f "$here/go.mod" ]; then
    echo "The program tether-utility is missing next to this script. Download both together:" >&2
    echo "  https://github.com/DragonUncaged/Tether-Utility/releases" >&2
    exit 1
fi
if [ ! -x "$bin" ]; then
    echo "There is no tether-utility next to this script, and Go is not installed to build it." >&2
    echo "Only want to use it? Take the ready-made download: https://github.com/DragonUncaged/Tether-Utility/releases" >&2
    echo "Want to build it? The commands that install Go: https://github.com/DragonUncaged/Tether-Utility/blob/main/docs/build.md#git-and-go" >&2
    exit 1
fi

if [ "$(id -u)" != 0 ] && "$bin" needs-admin "$@"; then
    command -v sudo >/dev/null || {
        echo "This changes network settings, so run it as root. There is no sudo here to do that for you." >&2
        exit 1
    }
    # sudo drops these unless it is told to keep them.
    keep=
    for name in TETHER_PASSWORD TETHER_QR TETHER_STATE_DIR TETHER_CACHE_DIR; do
        eval "[ -z \"\${$name:-}\" ]" || keep="$keep,$name"
    done
    echo "This changes the network settings of this computer, so it needs your admin password." >&2
    exec sudo ${keep:+"--preserve-env=${keep#,}"} -- "$bin" "$@"
fi
exec "$bin" "$@"
