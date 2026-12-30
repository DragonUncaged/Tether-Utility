#!/usr/bin/env bash
# install-tunnel-service.sh — install the privileged tunnel helper on Linux
# (systemd). This is the "Install tunnel service" button's backend, also usable
# from the CLI:  tlu-desktop service-install
#
# What it does (plan §6.4 "privilege split"):
#   - copies the tlu-desktop binary to /usr/local/lib/tetherlinkutility/
#   - installs tetherlinkutility-tunnel.service, running as root but ONLY
#     serving the Unix socket for the user passed in --allow-uid
#   - the socket lives in /run/tetherlinkutility/tunnel.sock (RuntimeDirectory)
#
# TODO(agent): make idempotent (re-run = upgrade), verify the binary hash,
# support --uninstall, and print what will change before doing it.
set -euo pipefail

BIN_SRC="${1:-$(command -v tlu-desktop || true)}"
ALLOW_USER="${SUDO_USER:-$(id -un)}"
ALLOW_UID="$(id -u "$ALLOW_USER")"
LIB_DIR=/usr/local/lib/tetherlinkutility
UNIT=/etc/systemd/system/tetherlinkutility-tunnel.service

if [[ $EUID -ne 0 ]]; then
  echo "run as root (sudo $0 <path-to-tlu-desktop>)" >&2
  exit 1
fi
if [[ -z "$BIN_SRC" || ! -x "$BIN_SRC" ]]; then
  echo "tlu-desktop binary not found (arg 1 or \$PATH)" >&2
  exit 1
fi

install -d -m 0755 "$LIB_DIR"
install -m 0755 "$BIN_SRC" "$LIB_DIR/tlu-desktop"

cat > "$UNIT" <<EOF
[Unit]
Description=Tether Link Utility tunnel helper (privileged; Unix socket only)
After=network-online.target
Wants=network-online.target

[Service]
# Runs as root because it creates a TUN device and changes routes/DNS, but it
# does not listen on the network: only a Unix socket, and only for ALLOW_UID.
Type=simple
ExecStart=$LIB_DIR/tlu-desktop tun-helper --allow-uid $ALLOW_UID
RuntimeDirectory=tetherlinkutility
RuntimeDirectoryMode=0750
Restart=on-failure
RestartSec=2
# Hardening: the helper needs CAP_NET_ADMIN only.
AmbientCapabilities=CAP_NET_ADMIN CAP_NET_RAW
CapabilityBoundingSet=CAP_NET_ADMIN CAP_NET_RAW
NoNewPrivileges=yes
ProtectSystem=strict
ProtectHome=read-only
PrivateTmp=yes
ReadWritePaths=/run/tetherlinkutility
# sing-box is spawned by the helper; give it a place for its log.
StateDirectory=tetherlinkutility

[Install]
WantedBy=multi-user.target
EOF

systemctl daemon-reload
systemctl enable --now tetherlinkutility-tunnel.service
echo "installed; socket: /run/tetherlinkutility/tunnel.sock (allowed uid: $ALLOW_UID)"
systemctl --no-pager --lines=5 status tetherlinkutility-tunnel.service || true
