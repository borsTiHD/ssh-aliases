# Installation

<LatestRelease />

## Requirements

**Your computer**

- Linux, including WSL, on amd64 or arm64.
- OpenSSH's `ssh` available in `PATH`.
- The download and installation tools listed for the chosen method below.
- Bash or Zsh only if you want the optional local shell integration.

**Your server**

- Bash and a POSIX-compatible SSH command shell.
- `cat`, `wc`, `mkdir`, `chmod`, `find`, `id`, `rm` and `rmdir`.
- `find` support for `-maxdepth`, `-uid`, `-mtime` and `-exec ... +`.
  The tested environment uses GNU tools.

No SCP/SFTP, remote binary or permanent remote loading hook is required.
macOS and native Windows are not supported. WSL uses the Linux binary.

## Release downloads

All files come from the latest stable
[GitHub release](https://github.com/borsTiHD/ssh-aliases/releases/latest).
Choose the architecture reported by `uname -m`:

| Architecture | `uname -m` | Archive |
|---|---|---|
| amd64 | `x86_64` or `amd64` | [Download Linux amd64](https://github.com/borsTiHD/ssh-aliases/releases/latest/download/ssha_linux_amd64.tar.gz) |
| arm64 | `aarch64` or `arm64` | [Download Linux arm64](https://github.com/borsTiHD/ssh-aliases/releases/latest/download/ssha_linux_arm64.tar.gz) |

[Download SHA-256 checksums](https://github.com/borsTiHD/ssh-aliases/releases/latest/download/ssha_SHA256SUMS).
Verify the archive you download before installing it.

## Installation methods

Both methods verify the archive and install to `~/.local/bin/ssha`. A failed
download or checksum stops installation. No Go, Bun, Node.js or `sudo` is
required. Your network must allow HTTPS to `github.com` and
`release-assets.githubusercontent.com`.

### Installer

This optional one-liner detects Linux amd64/arm64 and removes its temporary
downloads. It does not modify shell configuration. It requires Bash, `curl`,
`uname`, `grep`, `sha256sum`, `tar`, `mkdir`, `install`, `mktemp`, `rm` and
`rmdir`.

::: warning Before using the installer
The installer executes downloaded code. You must trust the GitHub repository.
The archive checksum does not authenticate the installer script.
[Read the installer first](https://github.com/borsTiHD/ssh-aliases/releases/latest/download/install.sh),
or use the manual method to inspect each step.
:::

```sh
bash -o pipefail -c 'curl -fL --proto "=https" --proto-redir "=https" "https://github.com/borsTiHD/ssh-aliases/releases/latest/download/install.sh" | sh'
```

### Manual

Run these steps in a new, empty download directory. On 64-bit ARM, set
`ARCH=arm64` in the first line. They require `curl`, `grep`, `sha256sum`,
`tar`, `mkdir` and `install`.

```sh
ARCH=amd64
RELEASE=https://github.com/borsTiHD/ssh-aliases/releases/latest/download

curl -fL --proto '=https' --proto-redir '=https' \
  -o "ssha_linux_${ARCH}.tar.gz" "$RELEASE/ssha_linux_${ARCH}.tar.gz" &&
curl -fL --proto '=https' --proto-redir '=https' \
  -o ssha_SHA256SUMS "$RELEASE/ssha_SHA256SUMS" &&
grep " ssha_linux_${ARCH}.tar.gz\$" ssha_SHA256SUMS | sha256sum -c - &&
  tar -xzf "ssha_linux_${ARCH}.tar.gz" ssha &&
  mkdir -p "$HOME/.local/bin" &&
  install -m 0755 ssha "$HOME/.local/bin/ssha" &&
  "$HOME/.local/bin/ssha" --version
```

## Add ssha to PATH

Both installation methods put the binary in `~/.local/bin/ssha`.
Add this line to your local `~/.bashrc` or `~/.zshrc` if that directory is
not already in `PATH`:

```sh
export PATH="$HOME/.local/bin:$PATH"
```

Open a new terminal, or run the same line in the current shell, then verify:

```sh
ssha --version
ssha doctor
```

For remote use, that is all the shell setup you need.
[Local alias loading and completion](./shell-integration.md) are separate,
optional features. Put the PATH line before any optional `ssha init` hook.

## First connection

Follow the [quickstart](./quickstart.md) to create an alias file and connect:

```sh
ssha server-a
```

Configure the real host, user, port and key in `~/.ssh/config`.
Do not pass arbitrary SSH options to `ssha`.

## Update an installation

Run `ssha --check-updates` to check and optionally install a newer release, or
`ssha --update` to install it directly. Versions up to v0.8.0 do not have this
function; repeat one of the installation methods on this page instead. Either
way, the existing binary is replaced only after the download and checksum check
succeed.

If a new release is published between the two downloads of the manual method,
the checksum check fails. Repeat the commands rather than skipping the check.

See [updates](./updates.md) for requirements, caching, offline use and configuration.

## Uninstall

If you used the methods on this page:

```sh
rm "$HOME/.local/bin/ssha"
```

Remove any voluntarily added `ssha init` line and completion file from your
local shell configuration. Keep the PATH line if other tools use
`~/.local/bin`. Your alias files and SSH configuration are not deleted or
changed by uninstalling the binary.
