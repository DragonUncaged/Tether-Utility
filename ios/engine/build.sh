#!/bin/sh
# Builds hev-socks5-tunnel (MIT licence), the engine of the iPhone app's tunnel, as a
# static library. The source is downloaded once from the project's own release and
# must match the hash below.
#
#   ios/engine/build.sh OUTPUT_FOLDER PLATFORM ARCH...
#   ios/engine/build.sh /tmp/engine macosx arm64
#
# PLATFORM is iphoneos, iphonesimulator or macosx. Xcode runs this by itself.
set -eu

version=2.21.0
sha256=c44024187f71ddcda046e719aae4176db53838601c0b76e92457046ef56c59fc
url=https://github.com/heiher/hev-socks5-tunnel/releases/download/$version/hev-socks5-tunnel-$version.tar.xz

here=$(cd "$(dirname "$0")" && pwd)
out=$1
platform=$2
shift 2
case $platform in
iphoneos) minimum=-miphoneos-version-min=17.0 ;;
iphonesimulator) minimum=-mios-simulator-version-min=17.0 ;;
macosx) minimum=-mmacosx-version-min=14.0 ;;
*) echo "unknown platform $platform" >&2; exit 2 ;;
esac

library=$out/libhev-socks5-tunnel.a
made_from="$version $sha256 $platform $* $(cat "$here/build.sh" "$here/bind-interface.patch" | shasum -a 256)"
if [ -f "$library" ] && [ "$(cat "$out/made-from" 2>/dev/null)" = "$made_from" ]; then
    exit 0
fi
mkdir -p "$out"

archive=${TETHER_ENGINE_CACHE:-$HOME/Library/Caches/tether-utility}/hev-socks5-tunnel-$version.tar.xz
is_genuine() { echo "$sha256  $1" | shasum -a 256 -c - >/dev/null 2>&1; }
if ! is_genuine "$archive"; then
    mkdir -p "$(dirname "$archive")"
    echo "Downloading $url"
    curl -fsSL --retry 3 -o "$archive.$$" "$url"
    if ! is_genuine "$archive.$$"; then
        rm -f "$archive.$$"
        echo "error: the download does not match the expected SHA-256 hash" >&2
        exit 1
    fi
    mv "$archive.$$" "$archive"
fi

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
sdk=$(xcrun --sdk "$platform" --show-sdk-path)
clang=$(xcrun --sdk "$platform" -f clang)

build() { # ARCH
    mkdir "$work/$1"
    tar -xJf "$archive" -C "$work/$1" --strip-components 1
    patch -s -f -p1 -d "$work/$1" <"$here/bind-interface.patch"
    # The app shows these texts under "Licences", so a new version must not change them unnoticed.
    for text in LICENSE src/core/LICENSE third-part/hev-task-system/LICENSE third-part/lwip/LICENSE third-part/yaml/LICENSE; do
        python3 -I -c 'import sys; sys.exit(open(sys.argv[1]).read().strip() not in open(sys.argv[2]).read())' \
            "$work/$1/$text" "$here/../App/licences.txt" || { echo "error: ios/App/licences.txt lacks $text" >&2; exit 1; }
    done
    flags="-arch $1 -isysroot $sdk $minimum"
    # A clean environment, because Xcode's settings would reach the compiler too.
    env -i PATH="$PATH" HOME="$HOME" TMPDIR="${TMPDIR:-/tmp}" REV_ID="$version" \
        make -s -j4 -C "$work/$1" PP="$clang" CC="$clang" AR="$(xcrun -f ar)" CFLAGS="$flags" static \
        >"$work/$1.log" 2>&1 || { cat "$work/$1.log" >&2; exit 1; }
    xcrun libtool -static -no_warning_for_no_symbols -o "$work/$1.a" \
        "$work/$1/bin/libhev-socks5-tunnel.a" "$work/$1"/third-part/*/bin/*.a
}

for arch in "$@"; do
    build "$arch"
    set -- "$@" "$work/$arch.a"
    shift
done
xcrun lipo -create "$@" -output "$library"
echo "$made_from" >"$out/made-from"
