#!/usr/bin/env bash
# restore-network-linux.sh — put DNS + IPv6 back after a crashed or killed
# tunnel session (plan §6.7 netguard). The state file is written by the app
# BEFORE it changes anything; this script is the last-resort path when the app
# or the helper cannot run (e.g. after a power cut).
#
# State file (JSON, one object): see internal/netguard/state.go
#   {"platform":"linux","interface":"wlan0","dnsServers":["192.168.1.1"],
#    "dnsMode":"resolved","ipv6Enabled":true,"tunName":"tun0"}
#
# TODO(agent): replace the jq parsing with a tiny Go subcommand
# (`tlu-desktop restore-network --state <file>`) so this script and the app
# share one implementation, and add `--dry-run`.
set -euo pipefail

STATE="${1:-$HOME/.config/tetherlinkutility/network-restore.txt}"
[[ -f "$STATE" ]] || { echo "no pending state at $STATE — nothing to restore"; exit 0; }

json() { python3 -c "import json,sys; d=json.load(open('$STATE')); print(d.get('$1',''))"; }
json_list() { python3 -c "import json,sys; d=json.load(open('$STATE')); print(' '.join(d.get('$1',[])))"; }

IFACE="$(json interface)"
MODE="$(json dnsMode)"
TUN="$(json tunName)"
V6="$(json ipv6Enabled)"
DNS_LIST="$(json_list dnsServers)"

echo "restoring: iface=$IFACE mode=$MODE tun=$TUN ipv6_was=$V6"

case "$MODE" in
  resolved)
    # Give the interface back to the router's DHCP-provided DNS.
    if [[ -n "$TUN" ]]; then resolvectl revert "$TUN" || true; fi
    resolvectl flush-caches || true
    ;;
  resolvconf)
    if [[ -n "$DNS_LIST" ]]; then
      printf 'nameserver %s\n' $DNS_LIST > /etc/resolv.conf
    else
      # No saved servers: let the network manager regenerate it if possible.
      if command -v resolvconf >/dev/null; then resolvconf -u || true; fi
      if systemctl is-active -q systemd-resolved; then resolvectl dns "$IFACE" "" || true; fi
    fi
    ;;
  *)
    echo "unknown dnsMode '$MODE' — leaving DNS alone" >&2
    ;;
esac

if [[ "$V6" == "True" || "$V6" == "true" ]]; then
  sysctl -w "net.ipv6.conf.${IFACE}.disable_ipv6=0" || true
fi

# Verify: DNS must answer again through the normal path.
getent hosts example.com >/dev/null && echo "DNS OK" || echo "DNS still broken — check /etc/resolv.conf and resolvectl status" >&2
