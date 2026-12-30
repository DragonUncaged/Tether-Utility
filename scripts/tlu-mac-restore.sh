#!/usr/bin/env bash
# tlu-mac-restore.sh — macOS restore for the tunnel mode (plan §6.3).
# Mirrors the vendor's tlu-mac-tunnel.sh restore path:
#   networksetup -setdnsservers "<service>" Empty | <saved list>
#   networksetup -setv6automatic "<service>"
#   killall -HUP mDNSResponder
#
# State: ~/Library/Application Support/tetherlinkutility/network-restore.txt
#   {"platform":"darwin","interface":"Wi-Fi","dnsServers":["192.168.1.1"],
#    "ipv6Enabled":true}
#
# TODO(agent): find the interface name from `route -n get default` and map it
# to a service name via `networksetup -listnetworkserviceorder` instead of
# asking the user; fold this into `tlu-desktop restore-network`.
set -euo pipefail

STATE="${1:-$HOME/Library/Application Support/tetherlinkutility/network-restore.txt}"
[[ -f "$STATE" ]] || { echo "no pending state at $STATE"; exit 0; }

SERVICE="$(python3 -c "import json;print(json.load(open('$STATE'))['interface'])")"
echo "restoring DNS on service: $SERVICE"

# Empty => back to DHCP-provided DNS.
networksetup -setdnsservers "$SERVICE" Empty
networksetup -setv6automatic "$SERVICE"
killall -HUP mDNSResponder || true

echo "done; current DNS:"; networksetup -getdnsservers "$SERVICE"
