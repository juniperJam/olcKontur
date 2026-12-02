#!/usr/bin/env bash
# ai-generated: build and install this checkout with an isolated Kontur Talk configuration.
set -euo pipefail

service=false
if [[ ${1:-} == --service ]]; then
    service=true
    shift
fi
if [[ $# -lt 2 || $# -gt 3 || ! "$1" =~ ^(srv|cnc)$ ]]; then
    printf 'Usage: bash install-ktalk.sh [--service] srv|cnc https://SPACE.ktalk.ru/ROOM [key-file]\n' >&2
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
if [[ "$service" == true ]] && { (( EUID != 0 )) || ! command -v systemctl >/dev/null || [[ ! -d /run/systemd/system ]]; }; then
    printf 'The --service option requires root and systemd.\n' >&2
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
trap 'rm -rf -- "${build_dir:?}"' EXIT
go_bin=$(command -v go || true)
if [[ -z "$go_bin" ]]; then
    version=1.26.3
    case "$(uname -s):$(uname -m)" in
        Linux:x86_64)
            arch=amd64
            checksum=2b2cfc7148493da5e73981bffbf3353af381d5f93e789c82c79aff64962eb556
            ;;
        Linux:aarch64|Linux:arm64)
            arch=arm64
            checksum=9d89a3ea57d141c2b22d70083f2c8459ba3890f2d9e818e7e933b75614936565
            ;;
        *)
            printf 'Install Go %s for this platform and rerun the installer.\n' "$version" >&2
            exit 2
            ;;
    esac
    cache_dir="${XDG_CACHE_HOME:-$HOME/.cache}/olcrtc-ktalk"
    toolchain="$cache_dir/go$version-linux-$arch"
    go_bin="$toolchain/bin/go"
    if [[ ! -x "$go_bin" ]]; then
        archive="$build_dir/go.tar.gz"
        printf 'Downloading Go %s for Linux %s...\n' "$version" "$arch" >&2
        curl --fail --silent --show-error --location --proto '=https' --proto-redir '=https' \
            "https://go.dev/dl/go$version.linux-$arch.tar.gz" -o "$archive"
        printf '%s  %s\n' "$checksum" "$archive" | sha256sum --check --status
        tar -xzf "$archive" -C "$build_dir"
        mkdir -p -- "$cache_dir"
        mv -T -- "$build_dir/go" "$toolchain" || [[ -x "$go_bin" ]]
    fi
fi
(cd -- "$root" && CGO_ENABLED=0 "$go_bin" build -trimpath -o "$build_dir/olcrtc-ktalk" ./cmd/olcrtc)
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
if [[ "$service" == true ]]; then
    bash "$root/enable-ktalk-service.sh" "$role"
else
    printf 'Run: %q %q\n' "$bin_dir/olcrtc-ktalk" "$config"
fi
printf 'Shared key file: %s\n' "$key_file"
