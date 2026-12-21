# Installation

<!-- SSHA_RELEASE -->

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

<!-- SSHA_INSTALLATION -->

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

`ssha` only checks and announces updates; it does not install them.
Run `ssha --check-updates`, then use this page's installation method again
for the newer published release. The existing binary is replaced only after
the download and checksum check succeed.

The commands request uncached responses and use a timestamp query parameter.
This helps immediately after a release, but does not replace successful
publication or checksum verification. If Pages is still publishing, wait
and retry rather than skipping the check.

See [updates](./updates.md) for caching, offline use and configuration.

## Uninstall

If you used the methods on this page:

```sh
rm "$HOME/.local/bin/ssha"
```

Remove any voluntarily added `ssha init` line and completion file from your
local shell configuration. Keep the PATH line if other tools use
`~/.local/bin`. Your alias files and SSH configuration are not deleted or
changed by uninstalling the binary.
