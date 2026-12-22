#!/usr/bin/env bash
# Builds the release archives in the Release workflow. To publish a new version,
# use scripts/release.sh instead.
set -euo pipefail

if [ "$#" -ne 1 ] || [[ ! "$1" =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ ]]; then
  echo "Usage: bash scripts/ci-build-release.sh vMAJOR.MINOR.PATCH[-prerelease]" >&2
  exit 1
fi

version="$1"
update_url="${SSHA_UPDATE_URL:-}"
# Keep in sync with safePagesURL in cmd/ssha-pages/page.go.
safe_url='^https://[A-Za-z0-9.-]+(:[0-9]+)?(/[A-Za-z0-9._~%/-]*)?(\?[A-Za-z0-9._~%=-]*)?$'
if [ -n "$update_url" ] && [[ ! "$update_url" =~ $safe_url ]]; then
  echo "SSHA_UPDATE_URL must be an HTTPS URL pointing to the public version.json," >&2
  echo "using only ASCII letters, digits and . _ ~ % / - (optional query also =)" >&2
  exit 1
fi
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
    -ldflags "-s -w -X main.version=$version -X 'main.updateURL=$update_url'" -o "$temp/ssha" ./cmd/ssha
  tar --create --file=- --format=gnu --sort=name \
    --owner=0 --group=0 --numeric-owner --mode='u+rwX,go+rX,go-w' \
    --mtime="@$SOURCE_DATE_EPOCH" \
    -C "$temp" ssha -C "$root" README.md |
    gzip -n -9 > "dist/ssha_${version}_linux_${arch}.tar.gz"
done

(
  cd dist
  sha256sum "ssha_${version}_linux_amd64.tar.gz" \
    "ssha_${version}_linux_arm64.tar.gz" > "ssha_${version}_SHA256SUMS"
)
