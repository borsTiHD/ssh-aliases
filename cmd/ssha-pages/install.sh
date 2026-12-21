#!/bin/sh
# Defer installation until the function and final invocation arrive through the pipe.
install_ssha() {
set -eu

for tool in uname curl date sha256sum tar mkdir install mktemp rm rmdir; do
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
VERSION={{.Version}}

WORK_DIR=$(mktemp -d)
cleanup() {
  rm -f -- "$WORK_DIR/ssha" "$WORK_DIR/ssha_${VERSION}_linux_${ARCH}.tar.gz" "$WORK_DIR/ssha_${VERSION}_SHA256SUMS"
  rmdir -- "$WORK_DIR"
}
trap cleanup EXIT
trap 'exit 1' HUP INT TERM
cd "$WORK_DIR"

{{.Installation}} || {
  printf 'ssha installer: installation failed\n' >&2
  exit 1
}

printf 'Installed ssha to %s/.local/bin/ssha\nAdd %s/.local/bin to PATH if needed. Shell configuration was not changed.\n' "$HOME" "$HOME"
}

install_ssha
