# JSON output

JSON listings use `schema_version: 1`. On a read error, stdout stays empty
and the error appears on stderr; no partial JSON result is emitted.

## Alias listing

```sh
ssha list --json
ssha list --json server-a
```

| Field | Meaning |
|---|---|
| `schema_version` | Currently `1` |
| `host` | Entered host without user prefix, or `null` for the complete overview |
| `sources` | Selected source files with `context`, `path`, `exists`, `load_position` |
| `aliases` | Recognized definitions with `name`, `context`, `source` |
| `overrides` | Repeated names within the same context, their ordered `definitions` and `winner` |
| `functions` | Recognized function declarations with `name`, `context`, `source` |
| `function_overrides` | Repeated function names within the same context, with ordered `definitions` and `winner` |
| `host_files` | Available valid exact host filenames, only in the complete overview |
| `pattern_files` | Available valid pattern filenames, only in the complete overview |
| `ignored_host_files` | Other regular filenames that cannot be selected, only in the complete overview |

Source paths are relative to the XDG configuration root, using `/`, for
example `ssha/shared`. Source locations contain `path` and 1-based `line`.
`load_position` is 1-based within each context.

The complete overview separates local (`local`, then `shared`) and remote
(`shared`, then `remote/common`) contexts. Shared files can therefore appear
in both. A host-specific query has only remote sources, including matching
patterns before the exact host file. Its three filename lists are empty.

Alias and function overrides are calculated independently. A matching alias
and function name is therefore not a cross-category override.

Filename discovery follows symlinks to regular files without reading their
contents. Invalid UTF-8 in filenames becomes the JSON replacement character.
An override's last definition wins within that context, not across unrelated
local and remote sessions.

### Host-specific example

For these two files and no common file or matching patterns:

```sh
# ssha/shared, line 1
alias ll='ls -la'

# ssha/remote/hosts/server-a, line 1
alias ll='ls -lah'
```

The result is:

```json
{
  "schema_version": 1,
  "host": "server-a",
  "sources": [
    {"context": "remote", "path": "ssha/shared", "exists": true, "load_position": 1},
    {"context": "remote", "path": "ssha/remote/common", "exists": false, "load_position": 2},
    {"context": "remote", "path": "ssha/remote/hosts/server-a", "exists": true, "load_position": 3}
  ],
  "aliases": [
    {"name": "ll", "context": "remote", "source": {"path": "ssha/shared", "line": 1}},
    {"name": "ll", "context": "remote", "source": {"path": "ssha/remote/hosts/server-a", "line": 1}}
  ],
  "overrides": [
    {
      "name": "ll",
      "context": "remote",
      "definitions": [
        {"path": "ssha/shared", "line": 1},
        {"path": "ssha/remote/hosts/server-a", "line": 1}
      ],
      "winner": {"path": "ssha/remote/hosts/server-a", "line": 1}
    }
  ],
  "functions": [],
  "function_overrides": [],
  "host_files": [],
  "pattern_files": [],
  "ignored_host_files": []
}
```

Like the text listing, this recognizes a deliberately limited subset of alias
and function declarations, not all possible shell behavior. Multiline strings,
here-documents, dynamic definitions and unusual shell syntax can produce false
positives or omissions. See
[listing limitations](../aliases.md#inspect-aliases).

## SSH hosts

```sh
ssha hosts --json
```

For a `Host server-a` directive on line 1 of `~/.ssh/config`:

```json
{
  "schema_version": 1,
  "hosts": [
    {
      "name": "server-a",
      "sources": [{"path": ".ssh/config", "line": 1}]
    }
  ]
}
```

Hosts are sorted and deduplicated. Every unique declaration contributes a
source containing `path` and 1-based `line`. Paths inside your home are
home-relative; other paths are absolute.
With no hosts, the result is `{"schema_version":1,"hosts":[]}`.

This is static discovery of declared names, not resolved SSH settings or
reachability. It neither executes `Match exec` nor starts SSH.
See [host discovery](../ssh-configuration.md#host-discovery).
