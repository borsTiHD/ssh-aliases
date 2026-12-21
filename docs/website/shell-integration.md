# Local shell integration

No shell hook is needed for remote aliases. Everything on this page is
optional, local and installed manually.

## Load local aliases

Place your installation directory in `PATH` **before** calling the hook.
For a Bash `~/.bashrc`:

```sh
export PATH="$HOME/.local/bin:$PATH"
eval "$(ssha init bash)"
```

For a Zsh `~/.zshrc`:

```sh
export PATH="$HOME/.local/bin:$PATH"
eval "$(ssha init zsh)"
```

The emitted hook silently loads `ssha/local`, then `ssha/shared`, if they
exist. It does not load remote common, pattern or host-specific files.
Those contents are trusted shell code and execute in your local shell.

If using a custom absolute `XDG_CONFIG_HOME`, export it before `eval`:

```sh
export XDG_CONFIG_HOME="$HOME/my-config"
export PATH="$HOME/.local/bin:$PATH"
eval "$(ssha init bash)"
```

If another configuration file sources the hook, put PATH/XDG setup before
that `source` call. See [configuration location](./aliases.md#configuration-location).

Generating the hook does not execute alias files or modify configuration.
Update checking at shell startup is off by default. To opt in, export
`SSHA_INIT_UPDATE_CHECK=1` before the hook; see [updates](./updates.md#shell-startup).
Messages go to stderr, never into the generated shell code.

## Bash completion

With Bash and `bash-completion` installed:

```sh
mkdir -p "$HOME/.local/share/bash-completion/completions"
ssha completion bash > "$HOME/.local/share/bash-completion/completions/ssha"
```

Make sure your distribution's `bash-completion` is enabled, then open a new
shell. The script completes commands, options, SSH hosts and valid exact
alias-host filenames.

## Zsh completion

```sh
mkdir -p "$HOME/.zfunc"
ssha completion zsh > "$HOME/.zfunc/_ssha"
```

Add your custom completion directory to `fpath` **before** `compinit` in
`~/.zshrc`:

```sh
fpath=("$HOME/.zfunc" $fpath)
autoload -Uz compinit && compinit
```

If you already initialize completion elsewhere, add the `fpath` line before
that existing initialization. Start a new shell.

## Refresh completion

After upgrading `ssha`, regenerate the script using the same command and
restart the shell. This is also needed when upgrading an old completion
script to one supporting SSH host discovery.

Once installed, changes to SSH hosts and Includes appear on the next Tab
press; no cache refresh or shell restart is needed for those changes.
Completion combines `ssha hosts --plain` with valid exact filenames under
`ssha/remote/hosts/`, including names after a prefix such as `root@`.
Wildcard pattern files are not suggested.

Per completion, `ssha hosts --plain` runs once. It statically reads config
without starting SSH, executing aliases or evaluating `Match exec`.
If it fails, existing alias-file candidates remain available and no error
is printed into your prompt.

## Remove integration

Remove the voluntary hook line and completion file, then open a new shell.
Remove a custom `fpath` entry only if nothing else uses that directory.
The CLI never changes shell configuration automatically.
