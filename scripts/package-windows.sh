#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
version="$(sed -nE 's/^const appVersion = "([0-9]+\.[0-9]+\.[0-9]+)"$/\1/p' release.go)"
[[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]
[[ "${1:-v$version}" == "v$version" ]] || { echo "Tag does not match appVersion"; exit 1; }
grep -Fq "id=\"app-version\">$version</span>" ui/index.html
output="$PWD/dist/Device-Check-and-Update-$version-windows-x64.zip"
stage="$(mktemp -d)"
trap 'rm -rf "$stage"' EXIT
mkdir -p dist
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 "${GO:-go}" build -buildvcs=false -trimpath -ldflags '-s -w -H=windowsgui' -o "$stage/Device Check & Update.exe" .
cp -R Smartmontools "$stage/Smartmontools"
cp README-bg.md "$stage/"
(
 cd "$stage"
 sha256sum 'Device Check & Update.exe' Smartmontools/* > SHA256.txt
 sha256sum -c SHA256.txt
 zip -q -r "$output.new" 'Device Check & Update.exe' README-bg.md SHA256.txt Smartmontools
)
unzip -tq "$output.new"
mv -f "$output.new" "$output"
(cd dist && sha256sum "$(basename "$output")" > "$(basename "$output").sha256")
