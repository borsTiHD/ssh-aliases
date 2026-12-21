# Alias files

## Configuration location

Files live in `$XDG_CONFIG_HOME/ssha/` when `XDG_CONFIG_HOME` is an exported,
absolute path. If it is unset, empty or relative, the location is
`~/.config/ssha/`.

With a valid absolute value, only that location is used, even if it does
not exist. There is no fallback or merging with `~/.config/ssha/`.
The CLI, local hook and completion follow the same rule.

In this guide, `ssha/` means the selected configuration directory:

```text
ssha/
  local
  shared
  remote/
    common
    hosts/
      server-a
      web-*
```

These are regular shell source files, not directories with a special format.
The files and configuration directory may be symlinks, such as links into
your dotfiles repository.

## Loading order

| File | Optional local hook | Remote session |
|---|---|---|
| `ssha/local` | First | Never read or uploaded |
| `ssha/shared` | Second | After the remote `~/.bashrc` |
| `ssha/remote/common` | Never | After `shared` |
| `ssha/remote/hosts/<pattern>` | Never | Matching patterns, general before specific |
| `ssha/remote/hosts/<host>` | Never | Last |

Later definitions win. The remote Bash first loads its existing `~/.bashrc`.
An absent optional file or configuration directory is allowed, including
having no alias files at all. Other read errors stop the connection.
Dangling symlinks count as missing files; non-regular sources cause an error.

Contents are uploaded unchanged with safe newlines between files.
`ssha/local` is not read or transferred for a connection. No alias directory
is created on the server.

## Example files

```sh
# ~/.config/ssha/shared
alias ll='ls -la'
alias gs='git status'
```

```sh
# ~/.config/ssha/remote/common
alias logs='journalctl -f'
```

```sh
# ~/.config/ssha/remote/hosts/server-a
alias logs='docker logs -f app'
```

`ssha server-a` uses the Docker definition of `logs`; another host without
an override uses `journalctl`.

## Host patterns

Host files may contain:

- `*`: zero or more characters.
- `?`: exactly one character.

Matching covers the whole entered host, without the user prefix.
`web-*` matches `web-1` and `web-2`. A file named `web` is an exact host file,
not a prefix pattern.

Create pattern filenames with quotes to avoid local shell expansion:

```sh
mkdir -p "$HOME/.config/ssha/remote/hosts"
printf "%s\n" "alias logs='journalctl -u nginx -f'" \
  >> "$HOME/.config/ssha/remote/hosts/web-*"
```

If multiple patterns match, load them in this deterministic order:

1. More wildcard operators first.
2. Then fewer literal characters first.
3. Then lexicographically by filename.
4. Finally, load the exact host file, which can override every pattern.

Character classes, negation and escape syntax are not supported.
Patterns otherwise use the same ASCII host characters as exact names.
Prefer narrow patterns; `remote/common` already applies to every host.

The entered name selects files, not the hostname resolved by SSH.
`ssha admin@server-a` still selects `server-a`.
A target named `common` loads `remote/common`, any matching patterns, and
then `remote/hosts/common`.

## Inspect aliases

```sh
ssha list
ssha list server-a
ssha list --json server-a
```

The complete listing shows local, shared and common definitions, then
available exact host files and pattern files separately.
The host-specific listing shows the selected remote sources in load order.
Invalid filenames appear under "Ignored host files" and are never loaded.
`ssha hosts` and completion only show concrete names, not patterns.

Only simple, single-line definitions such as `alias ll='ls -la'` are
recognized for aliases. Multiple definitions of the same name are retained
with their source order.

Functions are listed separately from aliases. The static scanner recognizes
`name() {`, `name () {`, `function name {` and `function name() {`.
Whitespace and the opening brace on the following relevant line are supported.
Names use the same limited ASCII character set as aliases: letters, digits,
`_` and `-`. The output contains the function name and its 1-based declaration
line, not its body.

Alias and function names belong to separate categories. Repeated aliases and
repeated functions each have independent override information; an alias and a
function with the same name do not override each other.

Multiline, dynamic or conditional definitions, multiple assignments in one
`alias` command and complex names are not reliably parsed. An apparent
definition inside a function, multiline string or here-document may still be
listed. A listed function is not proof that it is defined on every execution
path.

Listing is a static overview, not an execution of the shell code.
Its limitations do not change the uploaded content.
[JSON output](./reference/json.md) documents the machine-readable form.

::: warning Only source files you trust
The remote Bash and optional local hook execute all source contents.
Listing and assembling do not execute them. Shared content must work in both
your local shell and remote Bash; there is no syntax translation.
:::
