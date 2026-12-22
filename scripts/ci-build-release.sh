#!/usr/bin/env bash
# Builds all release assets in the Release workflow. To publish a new version,
# use scripts/release.sh instead.
set -euo pipefail

if [ "$#" -ne 1 ] || [[ ! "$1" =~ ^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[0-9A-Za-z.-]+)?$ ]]; then
  echo "Usage: bash scripts/ci-build-release.sh vMAJOR.MINOR.PATCH[-prerelease]" >&2
  exit 1
fi

version="$1"
releases=https://github.com/borsTiHD/ssh-aliases/releases
root="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$root"
# Archive timestamps come from the release commit, so rebuilding a tag
# yields identical archives and checksums.
: "${SOURCE_DATE_EPOCH:=$(git log -1 --format=%ct 2>/dev/null || true)}"
if [[ ! "$SOURCE_DATE_EPOCH" =~ ^[0-9]+$ ]]; then
  echo "SOURCE_DATE_EPOCH must be a Unix timestamp; run in a Git checkout or set it explicitly" >&2
  exit 1
fi
mkdir -p dist
temp="$(mktemp -d)"
trap 'rm -f -- "$temp/ssha"; rmdir -- "$temp"' EXIT

for arch in amd64 arm64; do
  CGO_ENABLED=0 GOOS=linux GOARCH="$arch" GOAMD64=v1 GOARM64=v8.0 GOFLAGS= go build -trimpath \
    -ldflags "-s -w -X main.version=$version -X main.updateURL=$releases/latest/download/version.json" \
    -o "$temp/ssha" ./cmd/ssha
  tar --create --file=- --format=gnu --sort=name \
    --owner=0 --group=0 --numeric-owner --mode='u+rwX,go+rX,go-w' \
    --mtime="@$SOURCE_DATE_EPOCH" \
    -C "$temp" ssha -C "$root" README.md |
    gzip -n -9 > "dist/ssha_linux_${arch}.tar.gz"
done

sed "s/@VERSION@/$version/" scripts/install.sh > dist/install.sh
printf '{\n  "version": "%s",\n  "release_url": "%s/tag/%s"\n}\n' \
  "$version" "$releases" "$version" > dist/version.json

(
  cd dist
  sha256sum ssha_linux_amd64.tar.gz ssha_linux_arm64.tar.gz install.sh version.json > ssha_SHA256SUMS
)
