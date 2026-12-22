---
layout: home
hero:
  name: ssha
  text: Your aliases. On your servers.
  tagline: Load local alias files into an interactive remote Bash session. OpenSSH handles the connection.
  actions:
    - theme: brand
      text: Install ssha
      link: /installation
    - theme: alt
      text: Quickstart
      link: /quickstart
features:
  - title: OpenSSH stays in control
    details: Use your SSH configuration, keys, agent, host-key checks and terminal as usual.
  - title: No remote installation
    details: No binary or permanent loading hook is installed on your server.
  - title: You choose what runs
    details: Share aliases across hosts or override them per host. Updates are announced and only installed when you ask for it.
---

<LatestRelease />

## Quick installation

This one-liner detects Linux amd64/arm64, verifies the release checksum and
installs `ssha` to `~/.local/bin/ssha`.

```sh
bash -o pipefail -c 'curl -fL --proto "=https" --proto-redir "=https" "https://github.com/borsTiHD/ssh-aliases/releases/latest/download/install.sh" | sh'
```

::: warning Before running the installer
The command downloads and executes the installer. Review the installer script
linked on the [installation page](./installation.md#installation-methods), or
choose one of the manual installation methods there.
:::

## Who is it for?

`ssha` is a standalone command-line tool for **Linux, including WSL**, on
amd64 and arm64. The server needs Bash and standard command-line tools.
macOS and native Windows are not supported.

Keep aliases on your own computer and connect with `ssha server-a` or
`ssha user@server-a`. The remote session starts with its existing Bashrc,
then loads your selected alias files. Nothing is added to the server's
shell configuration.

## Start here

1. [Install the binary](./installation.md). You do not need Go or a source checkout.
2. [Create your first alias and connect](./quickstart.md).
3. [Organize aliases by host](./aliases.md), including host patterns.
4. [Check commands](./commands.md) or [diagnose a problem](./troubleshooting.md).

Local shell integration and completion are [optional](./shell-integration.md).
They are not needed to use aliases in an SSH session.

::: warning Alias files are executable code
Only use alias files you trust. The remote Bash and optional local hook execute
their contents. Listing and assembling files do not execute them.
:::
