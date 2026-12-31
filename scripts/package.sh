#!/bin/sh
# Makes the downloads for people who only want to use the command: the script and the
# program, ready to run without Go. Needs a Mac with Go. Changes nothing outside dist/.
#
#   scripts/package.sh
#
# The same commit gives the same files, byte for byte, on Macs with the same tools.
set -eu
cd "$(dirname "$0")/.."

command -v lipo >/dev/null || {
    echo "This needs lipo, to join the Mac programs for Apple and Intel chips. Run it on a Mac." >&2
    echo "If this is a Mac, run \"xcode-select --install\" first." >&2
    exit 1
}

# One version of Go for everybody who builds a release. Go downloads it by itself.
# 1.26 is the last one whose programs run on macOS 12.
export GOTOOLCHAIN=go1.26.12
# Nothing from this computer's own settings may change the result.
unset GOROOT
export GOENV=off GOFLAGS='' GOEXPERIMENT='' GOWORK=off CGO_ENABLED=0 GOAMD64=v1 GOARM64=v8.0
export TZ=UTC LC_ALL=C COPYFILE_DISABLE=1

out=$PWD/dist
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
time=$(git log -1 --date=format-local:%Y%m%d%H%M.%S --format=%cd)
goroot=$(go env GOROOT)
modules=$(go env GOMODCACHE)

build() { # SYSTEM ARCH PROGRAM
    (cd desktop && GOOS=$1 GOARCH=$2 go build -trimpath -buildvcs=false -ldflags='-s -w' -o "$3" ./cmd/tether-utility)
}

# Programs made with Go have to come with these texts.
licences() {
    echo "The program tether-utility contains parts of the projects below. These are their licences."
    echo "sing-box is not in this download. The program fetches it, with its licence, when it first connects."
    notice "Go, $GOTOOLCHAIN" "$goroot"
    for system in darwin linux windows; do
        (cd desktop && GOOS=$system go list -deps \
            -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}}|{{.Dir}}{{end}}{{end}}' ./cmd/tether-utility)
    done >"$work/found"
    sort -u "$work/found" >"$work/modules"
    [ -s "$work/modules" ] || {
        echo "go list found no packages in the program, so their licences would be missing." >&2
        exit 1
    }
    while IFS='|' read -r name folder; do
        notice "$name" "$folder"
    done <"$work/modules"
}
notice() { # NAME FOLDER
    printf '\n\n%s\n\n' "$1"
    cat "$2/LICENSE"
}

package() { # NAME SCRIPT PROGRAM NAME_OF_PROGRAM
    folder=$work/$1
    mkdir "$folder"
    cp "desktop/$2" "$folder/$2"
    cp "$3" "$folder/$4"
    cp "$work/licences" "$folder/LICENCES.txt"
    chmod 755 "$folder" "$folder/$2" "$folder/$4"
    chmod 644 "$folder/LICENCES.txt"
    for secret in "$PWD" "$HOME" "$goroot" "$modules" /Users/; do
        ! grep -rlaF -- "$secret" "$folder" || {
            echo "The files above contain a path of this computer: $secret" >&2
            exit 1
        }
    done
    touch -t "$time" "$folder"/* "$folder"
    # Every file by name, because a folder lists them in any order.
    name=$1 script=$2
    set -- "$name" "$name/LICENCES.txt" "$name/$script" "$name/$4"
    case $script in
    *.ps1) (cd "$work" && /usr/bin/zip -qX9 "$out/$name.zip" "$@") ;;
    *)
        /usr/bin/tar -C "$work" --format ustar --no-xattrs --no-mac-metadata --uid 0 --gid 0 --uname root --gname root \
            -b 20 -n -cf "$work/$name.tar" "$@"
        /usr/bin/gzip -n9 <"$work/$name.tar" >"$out/$name.tar.gz"
        ;;
    esac
}

rm -rf "$out"
mkdir "$out"
licences >"$work/licences"

build darwin arm64 "$work/apple"
build darwin amd64 "$work/intel"
lipo -create "$work/apple" "$work/intel" -output "$work/mac"
build linux amd64 "$work/linux-x64"
build linux arm64 "$work/linux-arm64"
build windows amd64 "$work/windows-x64"
build windows arm64 "$work/windows-arm64"

package tether-utility-mac tether.sh "$work/mac" tether-utility
package tether-utility-linux-x64 tether.sh "$work/linux-x64" tether-utility
package tether-utility-linux-arm64 tether.sh "$work/linux-arm64" tether-utility
package tether-utility-windows tether.ps1 "$work/windows-x64" tether-utility.exe
package tether-utility-windows-arm64 tether.ps1 "$work/windows-arm64" tether-utility.exe

(cd "$out" && shasum -a 256 tether-utility-* >SHA256SUMS && ls -l && cat SHA256SUMS)
