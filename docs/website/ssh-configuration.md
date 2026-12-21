# SSH configuration

## Targets and connection options

Targets have the form `[user@]host`:

```sh
ssha server-a
ssha deploy@server-a
```

Hosts allow ASCII letters, digits, `.`, `_` and `-`; users also allow `+`.
Empty values, leading `-`, `.`, `..`, paths, whitespace, URI/port syntax and
IPv6 literals are rejected.

Put port, user, `IdentityFile`, `ProxyJump` and other options in
`~/.ssh/config` so upload and the main connection use the same settings:

```text
Host server-a
  HostName your-server.example
  User deploy
  Port 2222
  IdentityFile ~/.ssh/id_ed25519
  ProxyJump your-bastion
```

Replace these sample values with your own connection settings.
For IPv6 or a username outside the accepted CLI syntax, create an SSH host
alias with `HostName` and `User`, then pass that alias to `ssha`.

Alias-file selection uses `server-a`, **not** the resolved `HostName` or user.
OpenSSH retains responsibility for keys, agents, authentication, host-key
checks and terminal handling.

## Host discovery

```sh
ssha hosts
ssha hosts --plain
ssha hosts --json
```

The default table shows `HOST` and `SOURCE`. It reads concrete names from
`Host` directives in `~/.ssh/config` and recursively included files:

```text
Include ~/.ssh/*.config
Host server-a server-b
  User deploy
```

New files matching an Include are found on the next call.
Files not included are not searched.

- Multiple Include paths, globs, absolute paths, `~/`, quoted paths and
  escaped spaces are supported.
- Relative Include paths resolve from `~/.ssh`, not the current file's
  directory.
- Hidden path components match globs only when the corresponding pattern
  component explicitly starts with a dot.
- Keywords are case-insensitive; `Host=server-a` also works.
- `Host server-a server-b` yields two names. Wildcards and negated host names
  are excluded, but valid concrete names on the same line are retained.
- Names are kept case-sensitive, lexicographically sorted and deduplicated.
- Sources list path and 1-based line; repeated declarations retain every
  unique source, sorted by path and line. Paths inside your home are
  home-relative; other paths are absolute. Displayed table paths escape
  non-printable characters.
- Symlinks to regular files are allowed; the displayed source keeps the
  included path.

`HostName`, jump hosts and forwarding do not add names.
System configuration, `known_hosts` and names known only through alias-host
files are not included.

::: info A static list, not effective SSH configuration
Includes are searched even inside conditional `Host`/`Match` blocks.
`Match exec` never runs. No SSH process, DNS lookup, update check or
reachability test is performed.
:::

## Host-list errors and limits

Missing config files and Includes with no matches are allowed.
No matches produce an empty plain output, `hosts: []` in JSON, or just the
table header.

Read errors, non-regular files, malformed relevant directives, Include
cycles and resource-limit violations fail without partial output:

| Limit | Value |
|---|---|
| Include depth | 32 |
| File reads | 1024 |
| Total content | 16 MiB |
| Line length | 1 MiB |

Include expansions using `${VAR}`, `%` or `~anotherUser` are explicitly
unsupported. See [JSON reference](./reference/json.md#ssh-hosts) for structured output.

## Multiplexing

`ssha` uses two SSH connections: upload, then session. With passwords or MFA,
that can mean two authentications. OpenSSH multiplexing can reuse the
authenticated upload connection:

```text
Host *
  ControlMaster auto
  ControlPath ~/.ssh/cm-%C
  ControlPersist 10m
```

Check what applies to a target:

```sh
ssha doctor server-a
```

`ControlPersist` matters because upload exits before the session starts.
Without persistence, the connection closes and the session authenticates
again. Use `auto` or `autoask` for reuse; `yes` or `ask` does not reuse an
existing connection in this way. `ssha` does not set these options itself.

Before enabling it:

- Anyone able to access the socket, including your user or root, can reuse
  authentication during the persistence period, without another MFA prompt.
  Your organization's rules may disallow this.
- After a VPN or network change, a stale master may hang. For the affected
  host, `ssh -O exit server-a` closes it.
- The first connection determines options such as agent and port forwarding.
