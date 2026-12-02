#!/usr/bin/env bash
# ai-generated: build and install this checkout with an isolated Kontur Talk configuration.
set -euo pipefail

if [[ $# -lt 2 || $# -gt 3 || ! "$1" =~ ^(srv|cnc)$ ]]; then
    printf 'Usage: bash install-ktalk.sh srv|cnc https://SPACE.ktalk.ru/ROOM [key-file]\n' >&2
    exit 2
fi

role=$1
room=$2
key_input=${3:-}
if [[ ! "$room" =~ ^https://[a-zA-Z0-9.-]+\.ktalk\.ru/[a-zA-Z0-9_-]+$ ]]; then
    printf 'Use an HTTPS room link without PIN or invitation parameters.\n' >&2
    exit 2
fi
if [[ "$role" == cnc && -z "$key_input" ]]; then
    printf 'Provide the key file generated on the server.\n' >&2
    exit 2
fi

root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
config_dir="${XDG_CONFIG_HOME:-$HOME/.config}/olcrtc-ktalk"
bin_dir="${OLCRTC_KTALK_BIN_DIR:-$HOME/.local/bin}"
config="$config_dir/$role.yaml"
key_file="$config_dir/room.key"
umask 077
mkdir -p -- "$config_dir" "$bin_dir"

if [[ -n "$key_input" ]]; then
    key=$(<"$key_input")
elif [[ -f "$key_file" ]]; then
    key=$(<"$key_file")
else
    key=$(od -An -v -tx1 -N32 /dev/urandom | tr -d ' \n')
fi
if [[ ! "$key" =~ ^[[:xdigit:]]{64}$ ]]; then
    printf 'The key file must contain 64 hexadecimal characters.\n' >&2
    exit 2
fi
if [[ -f "$key_file" && "$(<"$key_file")" != "$key" ]]; then
    printf 'An existing installation uses a different key file.\n' >&2
    exit 2
fi

build_dir=$(mktemp -d)
trap 'rm -f -- "$build_dir/olcrtc-ktalk"; rmdir -- "$build_dir"' EXIT
(cd -- "$root" && CGO_ENABLED=0 go build -trimpath -o "$build_dir/olcrtc-ktalk" ./cmd/olcrtc)
install -m 755 -- "$build_dir/olcrtc-ktalk" "$bin_dir/olcrtc-ktalk"
if [[ ! -e "$key_file" ]]; then
    printf '%s\n' "$key" > "$key_file"
fi
if [[ ! -e "$config" ]]; then
    cat > "$config" <<EOF
mode: $role
auth:
  provider: ktalk
room:
  id: "$room"
crypto:
  key_file: room.key
net:
  transport: datachannel
  dns: "1.1.1.1:53"
EOF
    if [[ "$role" == cnc ]]; then
        cat >> "$config" <<'EOF'
socks:
  host: "127.0.0.1"
  port: 18808
EOF
    fi
fi
printf 'Run: %q %q\n' "$bin_dir/olcrtc-ktalk" "$config"
printf 'Shared key file: %s\n' "$key_file"
