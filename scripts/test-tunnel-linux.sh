#!/bin/sh
# Tests whole-computer mode on Linux inside a disposable container, because it
# changes DNS, IPv6 and routes. Needs Go and docker, podman or Apple's container.
set -eu
cd "$(dirname "$0")/../desktop"

tool=${CONTAINER_TOOL:-}
for t in docker podman container; do
    [ -n "$tool" ] || ! command -v $t >/dev/null || tool=$t
done
case $tool in
    "") echo "Install docker, podman or Apple's container first." >&2; exit 1 ;;
    container) access="--cap-add ALL" ;; # a virtual machine of its own
    *) access="--privileged --sysctl net.ipv6.conf.all.disable_ipv6=0 --sysctl net.ipv6.conf.default.disable_ipv6=0" ;;
esac

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
export GOOS=linux CGO_ENABLED=0
go build -o "$work/tether-utility" ./cmd/tether-utility
go test -c -o "$work/e2e.test" ./e2e
cp tether.sh "$work/"

run() {
    # shellcheck disable=SC2016,SC2086 # $@ is for the inner shell; several options in one variable
    "$tool" run --rm $access -v "$work:/t:ro" \
        -e TETHER_E2E=tunnel -e TETHER_E2E_CLI=/t/tether-utility -e TETHER_E2E_SCRIPT=/t/tether.sh \
        -e TETHER_E2E_USER=somebody -e TETHER_E2E_USER_PASS=correct-horse \
        docker.io/library/debian:13-slim sh -ec '
            apt-get update -qq
            apt-get install -y -qq --no-install-recommends ca-certificates iproute2 nftables procps sudo >/dev/null
            useradd -m -G sudo "$TETHER_E2E_USER"
            echo "$TETHER_E2E_USER:$TETHER_E2E_USER_PASS" | chpasswd
            exec /t/e2e.test -test.v -test.timeout 5m "$@"' sh "$@"
}

# Four parts side by side, each in a network of its own.
run -test.run 'TestTunnel/no_fallback_when_the_phone' >"$work/phone.log" 2>&1 &
phone=$!
run -test.run 'TestTunnel/no_fallback_when_the_Wi-Fi' >"$work/wifi.log" 2>&1 &
wifi=$!
run -test.run 'TestTunnel/a_normal_user' >"$work/user.log" 2>&1 &
user=$!
code=0
run -test.run TestTunnel -test.skip 'TestTunnel/(no_fallback|a_normal_user)' || code=1
wait $phone || code=1
wait $wifi || code=1
wait $user || code=1
cat "$work/phone.log" "$work/wifi.log" "$work/user.log"
exit $code
