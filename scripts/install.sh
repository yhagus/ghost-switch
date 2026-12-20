#!/bin/sh
set -eu

case $(uname -s) in
    Darwin) os=darwin ;;
    Linux) os=linux ;;
    *) echo "Unsupported OS" >&2; exit 1 ;;
esac
case $(uname -m) in
    arm64|aarch64) arch=arm64 ;;
    amd64|x86_64) arch=amd64 ;;
    *) echo "Unsupported architecture" >&2; exit 1 ;;
esac

base=${GHOST_SWITCH_RELEASE_URL:-https://github.com/yhagus/ghost-switch/releases/download/@VERSION@}
asset=ghost-switch-$os-$arch
bin=$HOME/.local/bin
mkdir -p "$bin"
stage=$(mktemp -d "$bin/.ghost-switch.XXXXXXXX")
trap 'rm -rf "$stage"' EXIT
curl -qfsSL -o "$stage/checksums.txt" "$base/checksums.txt"
curl -qfsSL -o "$stage/$asset" "$base/$asset"
expected=$(awk -v name="$asset" '$2 == name {print $1}' "$stage/checksums.txt")
if command -v sha256sum >/dev/null; then
    actual=$(sha256sum < "$stage/$asset")
else
    actual=$(shasum -a 256 < "$stage/$asset")
fi
if [ "$expected" != "${actual%% *}" ]; then
    echo "Checksum mismatch for $asset" >&2
    exit 1
fi
chmod 755 "$stage/$asset"
mv -f "$stage/$asset" "$bin/ghost-switch"
echo "Installed $bin/ghost-switch"
if [ ! -e "$bin/gsw" ] && [ ! -L "$bin/gsw" ]; then
    ln -s ghost-switch "$bin/gsw"
elif [ "$(readlink "$bin/gsw" 2>/dev/null || true)" != ghost-switch ]; then
    echo "Skipped shortcut: $bin/gsw already exists" >&2
    exit 0
fi
echo "Shortcut: $bin/gsw"
