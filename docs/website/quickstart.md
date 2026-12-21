# Quickstart

## 1. Install and check SSH

[Install ssha](./installation.md), then check:

```sh
ssha --version
ssha doctor
```

Use an SSH host you can already access. For example, configure `server-a` in
`~/.ssh/config`:

```text
Host server-a
  HostName your-server.example
  User your-user
```

Replace the example hostname and user with your own. Configure ports, keys
and jump hosts in this file, not as extra `ssha` arguments.
See [SSH configuration](./ssh-configuration.md).

## 2. Create a shared alias

With the default configuration location:

```sh
mkdir -p "$HOME/.config/ssha/remote/hosts"
printf "%s\n" "alias ll='ls -la'" >> "$HOME/.config/ssha/shared"
```

This appends an alias, preserving existing content. Check the file before
repeating it if you already have an `ll` definition. If you export an absolute
`XDG_CONFIG_HOME`, use its `ssha/` directory instead of `~/.config/ssha/`.
[Configuration paths](./aliases.md#configuration-location) explains the rule.

## 3. Inspect and connect

```sh
ssha list server-a
ssha doctor server-a
ssha server-a
```

In the remote Bash:

```sh
ll
exit
```

`ssha list server-a` shows simple aliases from the files selected for that
host. `doctor server-a` checks locally; it does not connect, but evaluating
your SSH configuration with `ssh -G` may execute your own `Match exec`
commands.

The connection has an upload step followed by an interactive session. You
may be asked to authenticate twice unless SSH
[multiplexing](./ssh-configuration.md#multiplexing) is configured.

## 4. Add a host-specific override

```sh
printf "%s\n" "alias ll='ls -lah'" >> "$HOME/.config/ssha/remote/hosts/server-a"
ssha list server-a
```

The host file loads last, overriding the shared `ll` for `server-a`.
The filename uses the **entered host name**, even when SSH resolves it to a
different `HostName`. `ssha root@server-a` uses the same alias files.

Next, learn the full [alias loading order](./aliases.md#loading-order) or
enable optional [local hooks and completion](./shell-integration.md).
