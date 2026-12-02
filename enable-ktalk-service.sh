#!/usr/bin/env bash
# ai-generated: enable the existing olcKontur installation as a systemd service.
set -euo pipefail

render_only=false
if [[ ${1:-} == --render ]]; then
    render_only=true
    shift
fi
if [[ $# -ne 1 || ! "$1" =~ ^(srv|cnc)$ ]]; then
    printf 'Usage: bash enable-ktalk-service.sh [--render] srv|cnc\n' >&2
    exit 2
fi

role=$1
unit="olcrtc-ktalk-$role.service"
config_dir="${XDG_CONFIG_HOME:-$HOME/.config}/olcrtc-ktalk"
binary="${OLCRTC_KTALK_BIN_DIR:-$HOME/.local/bin}/olcrtc-ktalk"
config="$config_dir/$role.yaml"

# Restrict paths to characters that are literal in systemd unit directives.
if [[ ! "$binary" =~ ^/[a-zA-Z0-9._/-]+$ || ! "$config" =~ ^/[a-zA-Z0-9._/-]+$ ]]; then
    printf 'Use absolute install paths without spaces or systemd special characters.\n' >&2
    exit 2
fi

render_unit() {
    cat <<EOF
[Unit]
Description=olcRTC Kontur Talk ($role)
Wants=network-online.target
After=network-online.target

[Service]
Type=simple
ExecStart=$binary $config
Restart=always
RestartSec=10s
TimeoutStopSec=15s
NoNewPrivileges=yes

[Install]
WantedBy=multi-user.target
EOF
}

if [[ "$render_only" == true ]]; then
    render_unit
    exit 0
fi

if (( EUID != 0 )) || ! command -v systemctl >/dev/null || [[ ! -d /run/systemd/system ]]; then
    printf 'Run as root on a Linux host using systemd.\n' >&2
    exit 2
fi
if [[ ! -x "$binary" || ! -r "$config" ]]; then
    printf 'Install olcKontur and its %s config first.\n' "$role" >&2
    exit 2
fi

temp_unit=$(mktemp)
trap 'rm -f -- "$temp_unit"' EXIT
render_unit > "$temp_unit"
install -m 644 -- "$temp_unit" "/etc/systemd/system/$unit"
systemctl daemon-reload
systemctl enable "$unit"
systemctl restart "$unit"
printf 'Status: systemctl status %s --no-pager\n' "$unit"
printf 'Logs:   journalctl -u %s -f\n' "$unit"
