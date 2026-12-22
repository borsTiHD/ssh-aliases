#!/bin/sh
# Release asset; scripts/ci-build-release.sh fills in the version.
# Defer installation until the function and final invocation arrive through the pipe.
install_ssha() {
set -eu

for tool in uname curl grep sha256sum tar mkdir install mktemp rm rmdir; do
  if ! command -v "$tool" >/dev/null 2>&1; then
    printf 'ssha installer: required command not found: %s\n' "$tool" >&2
    exit 1
  fi
done
if [ "$(uname -s)" != Linux ]; then
  printf 'ssha installer: only Linux (including WSL) is supported\n' >&2
  exit 1
fi
case "$(uname -m)" in
  x86_64|amd64) ARCH=amd64 ;;
  aarch64|arm64) ARCH=arm64 ;;
  *)
    printf 'ssha installer: unsupported architecture\n' >&2
    exit 1
    ;;
esac
: "${HOME:?ssha installer: HOME must be set}"
VERSION=@VERSION@
# The fixed version keeps archive and checksums from the same release.
RELEASE="https://github.com/borsTiHD/ssh-aliases/releases/download/$VERSION"
ARCHIVE="ssha_linux_${ARCH}.tar.gz"

WORK_DIR=$(mktemp -d)
cleanup() {
  rm -f -- "$WORK_DIR/ssha" "$WORK_DIR/$ARCHIVE" "$WORK_DIR/ssha_SHA256SUMS"
  rmdir -- "$WORK_DIR"
}
trap cleanup EXIT
trap 'exit 1' HUP INT TERM
cd "$WORK_DIR"

curl -fL --proto '=https' --proto-redir '=https' -o "$ARCHIVE" "$RELEASE/$ARCHIVE" &&
curl -fL --proto '=https' --proto-redir '=https' -o ssha_SHA256SUMS "$RELEASE/ssha_SHA256SUMS" &&
grep " $ARCHIVE\$" ssha_SHA256SUMS | sha256sum -c - &&
  tar -xzf "$ARCHIVE" ssha &&
  mkdir -p "$HOME/.local/bin" &&
  install -m 0755 ssha "$HOME/.local/bin/ssha" &&
  "$HOME/.local/bin/ssha" --version || {
  printf 'ssha installer: installation failed\n' >&2
  exit 1
}

printf 'Installed ssha to %s/.local/bin/ssha\nAdd %s/.local/bin to PATH if needed. Shell configuration was not changed.\n' "$HOME" "$HOME"
}

install_ssha
