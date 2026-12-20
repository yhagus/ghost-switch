#!/bin/sh
set -eu
version=${1:?expected vMAJOR.MINOR.PATCH}
printf '%s\n' "$version" | grep -Eq '^v[0-9]+\.[0-9]+\.[0-9]+$' || exit 1
out=${2:-dist}
mkdir "$out"
for os in darwin linux windows; do
    for arch in amd64 arm64; do
        name=ghost-switch-$os-$arch
        if [ "$os" = windows ]; then name=$name.exe; fi
        CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath \
            -ldflags "-X main.version=$version" -o "$out/$name" .
    done
done
for file in install.sh install.ps1; do
    sed "s/@VERSION@/$version/g" "scripts/install/$file" > "$out/$file"
done
cd "$out"
shasum -a 256 ghost-switch-* install.* > checksums.txt
shasum -a 256 -c checksums.txt
