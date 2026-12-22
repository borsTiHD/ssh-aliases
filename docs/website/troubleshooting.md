# Troubleshooting

## Doctor

Start locally:

```sh
ssha doctor
ssha doctor server-a
```

Without a target, checks whether `ssh` is on `PATH` and warns about invalid
alias-host filenames or an unreadable host-file directory.
With a target, also checks selected source files in loading order, including
matching patterns. Optional missing files are allowed.

Existing sources are syntax-checked with `bash -n`, never executed.
If local Bash is unavailable, that syntax check is skipped with a warning.
Symlinks to regular files are accepted; dangling links warn as missing,
and links to non-regular files fail.

With a target, `doctor` uses `ssh -G` to report whether upload and session
can share authentication through multiplexing. This does not connect,
but **does execute `Match exec` commands from your own SSH config**.
An inability to evaluate the config is an error.

To explicitly test reachability and remote Bash:

```sh
ssha doctor --connect server-a
```

This is a non-interactive SSH test. It does not upload aliases or open an
interactive session. Reports are written to stderr. Warnings return status
0; failed checks return a nonzero status.

## Command not found

If `ssha` was installed to `~/.local/bin`, put that directory in PATH:

```sh
export PATH="$HOME/.local/bin:$PATH"
ssha --version
```

Add the PATH line before the optional `ssha init` hook or any file sourcing
that hook. See [installation](./installation.md#add-ssha-to-path).

## Aliases missing or unexpectedly overridden

```sh
ssha list server-a
ssha doctor server-a
```

Check:

- The exported `XDG_CONFIG_HOME` and [configuration location](./aliases.md#configuration-location).
- The entered host name, not the resolved SSH hostname.
- File spelling and valid host/pattern syntax.
- [Loading order](./aliases.md#loading-order): later files and the exact
  host file override earlier ones.
- Shell compatibility: shared files must work in your local shell and Bash.
- Whether a complex alias is merely unsupported by the static listing.

Local-only aliases are intentionally not uploaded. The listing shows simple
functions separately from aliases, but it can miss complex definitions; see
[listing limitations](./aliases.md#inspect-aliases).

## Upload fails

`incomplete alias upload` means the bytes received remotely did not match
the expected size. A remote startup file that reads stdin during a
non-interactive SSH command can consume uploaded data.
Inspect your remote startup configuration rather than skipping the check.
The partial session file is removed.

The remote cache `~/.cache/ssh-aliases` must be owned by your remote user and
must not itself be a symlink. Preparation errors stop the connection.
Do not relax ownership/mode checks to make an upload succeed.
Confirm the [remote tools](./installation.md#requirements) are present.

## Asked for a password or MFA twice

Upload and interactive session are separate SSH connections.
If allowed by your security requirements, use
[OpenSSH multiplexing](./ssh-configuration.md#multiplexing).
Check effective settings with `ssha doctor server-a`.
`ControlPersist` and a reuse mode such as `ControlMaster auto` are needed.

## Connection hangs after a VPN or network change

If multiplexing is configured, the master connection may be stale:

```sh
ssh -O exit server-a
```

This terminates that host's shared SSH connection; it can affect other
sessions using the same master. Then try reconnecting.

## Banner or MOTD differs from ordinary SSH

The remote Bash is interactive, but not a login shell.
Login messages and MOTD can differ from `ssh server-a`.
`ssha` does not change remote profiles or reproduce MOTD artificially.
Upload suppresses non-error logging; the main connection uses normal
OpenSSH output.

## Update or download warning

Automatic update-check failures do not prevent SSH. Check connectivity or
use [offline mode](./updates.md#offline-use-and-endpoint-overrides).
Update checks and downloads need HTTPS access to `github.com` and
`release-assets.githubusercontent.com`.
For failed installation downloads, wait for release publication to finish
and retry. Never bypass checksum verification.

## Nonzero status on logout

The remote session's status is passed through. A failed last command can
produce a nonzero status even when the connection itself worked.
OpenSSH and the remote shell supply their own messages; `ssha` does not add
an error for the session's exit status.
