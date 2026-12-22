# Commands

## Complete syntax

```text
ssha <[user@]host>
ssha -- <[user@]host>
ssha list [host]
ssha list --json [host]
ssha hosts [--plain|--json]
ssha doctor [--connect] [host]
ssha init bash|zsh
ssha completion bash|zsh
ssha --check-updates
ssha --update
ssha --help
ssha -h
ssha --version
ssha -v
```

Without an argument, `ssha` writes usage to stderr and exits with status 1.
No arbitrary SSH options are forwarded.

## Connect

```sh
ssha server-a
ssha root@server-a
```

Starts an interactive remote Bash with the selected aliases.
Configure connection options in [SSH configuration](./ssh-configuration.md).

`list`, `hosts`, `doctor`, `init` and `completion` are reserved command names.
To connect to a host with one of those names:

```sh
ssha -- list
ssha -- hosts
ssha -- doctor
ssha -- init
ssha -- completion
```

## List aliases

```sh
ssha list
ssha list server-a
ssha list root@server-a
ssha list --json
ssha list --json server-a
```

Without a host, shows an overview and available exact host files and patterns.
With a host, shows the remote-relevant sources selected for that host.
The user prefix does not change file selection.

The `--json` option precedes the optional host.
See [listing limitations](./aliases.md#inspect-aliases) and
[JSON reference](./reference/json.md).

## List SSH hosts

```sh
ssha hosts
ssha hosts --plain
ssha hosts --json
```

Shows concrete host names statically declared in your personal SSH config
and its Includes. The default table has `HOST` and `SOURCE` columns.
`--plain` prints only names, one per line. `--json` prints structured
sources. These options are mutually exclusive.

It does not connect or check updates, and it does not execute `Match exec`.
See [host discovery](./ssh-configuration.md#host-discovery).

## Diagnose

```sh
ssha doctor
ssha doctor server-a
ssha doctor --connect server-a
```

Checks local prerequisites; with a host, also selected source files and
the evaluated SSH multiplexing configuration. `--connect` explicitly adds
a non-interactive remote test; a host is required.

Reports go to stderr. Warnings return status 0; failed checks return a
nonzero status. See [troubleshooting](./troubleshooting.md#doctor).

## Print shell code

```sh
ssha init bash
ssha init zsh
ssha completion bash
ssha completion zsh
```

`init` prints the optional local alias-loading hook. `completion` prints
a completion script. Neither edits your configuration.
See [manual setup](./shell-integration.md).

## Updates, help and version

```sh
ssha --check-updates
ssha --update
ssha --help
ssha --version
```

`--check-updates` always makes a fresh request, ignoring the update cache. It
reports the manifest URL, installed and detected versions, update status and
release link. In a terminal, it offers to install an available update.
`--update` installs it without asking. See [updates](./updates.md).
`-h` is equivalent to `--help`; `-v` to `--version`.
Help and version do not check for updates.

## Output and exit status

Normal output goes to stdout; errors, warnings and connection progress go
to stderr. Listing failures leave stdout empty.
Local errors normally return 1. SSH errors retain OpenSSH's status, such
as 255 for a connection failure.

The interactive session's exit status is passed through without an extra
`ssha` error message. A failed last remote command can therefore produce
a nonzero status on logout.
[Connection lifecycle](./connection.md#exit-status-and-signals) covers signals.
