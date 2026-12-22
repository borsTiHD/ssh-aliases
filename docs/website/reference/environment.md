# Environment variables

Export variables in your local environment before invoking `ssha`.
For shell hooks and completion, set configuration paths before loading
their code.

| Variable | Default | Effect |
|---|---|---|
| `XDG_CONFIG_HOME` | `~/.config` when unset, empty or relative | An exported absolute value selects only its `ssha/` subtree; no fallback or merging |
| `XDG_CACHE_HOME` | `~/.cache` when unset | Location of `ssha/update-check.json`, the local update result cache |
| `SSHA_UPDATE_URL` | `version.json` of the latest GitHub release in release binaries, otherwise none | Overrides the update endpoint and disables `ssha --update`; HTTPS without credentials is required |
| `SSHA_NO_UPDATE_CHECK` | Off | Exactly `1` disables automatic and manual checks and `ssha --update`, and leaves the cache untouched |
| `SSHA_INIT_UPDATE_CHECK` | Off | Exactly `1` opts `ssha init bash\|zsh` into update checks; disable flag takes precedence |
| `PATH` | Your shell's path | Must contain the installed `ssha` and OpenSSH `ssh`; local `doctor` uses Bash if available |

## Examples

Custom configuration root:

```sh
export XDG_CONFIG_HOME="$HOME/my-config"
ssha list
```

This selects `$HOME/my-config/ssha/`, not
`$HOME/my-config/` directly.

Offline use:

```sh
export SSHA_NO_UPDATE_CHECK=1
ssha server-a
```

Check during optional Zsh hook generation:

```sh
export PATH="$HOME/.local/bin:$PATH"
export SSHA_INIT_UPDATE_CHECK=1
eval "$(ssha init zsh)"
```

The tool does not modify your shell configuration.
See [alias files](../aliases.md), [updates](../updates.md) and
[shell integration](../shell-integration.md).
