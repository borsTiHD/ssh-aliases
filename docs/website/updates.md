# Updates

## Check and install

```sh
ssha --check-updates
ssha --update
```

`--check-updates` always requests fresh version metadata, regardless of the
cache, and updates the cache. It reports the manifest URL, installed version,
detected latest version, whether an update is available, and the release link.
In a terminal, it then asks whether to install an available update; the default
is no. If input or output is redirected, it only prints the report. Missing
configuration or request failure causes an error; request errors include the
manifest URL.

`--update` installs an available update without asking.
**Without one of these two commands, nothing is downloaded or installed.**

## How the update works

`ssha` downloads the archive for your architecture from the same GitHub
Releases page that it checks, verifies its SHA-256 checksum and starts the new
version once with `--version`. Only then does it replace its own file. If any
step fails or is interrupted, the previous version stays installed. Running
sessions are not affected; the next call uses the new version. If `ssha` is
called through a symlink, the link is kept and its target is replaced.

The checksum detects damaged downloads. It is not a signature: as with the
installer, you must trust the GitHub repository.

`ssha` never uses `sudo`. It only updates itself if

- it is a release build, not one from `go install`,
- `SSHA_UPDATE_URL` is not set to a different address,
- its file belongs to you and you can write to its directory.

Otherwise, update it the way it was installed, for example with the
[installation](./installation.md) commands or a package manager. Do not use
`--update` for a copy managed by a package manager or version manager, even if
the file belongs to you.

After an update, [refresh the completion script](./shell-integration.md#refresh-completion)
if you use one.

Versions up to v0.8.0 cannot update themselves. Repeat the
[installation](./installation.md) once for a newer release.

To return to an older release, run its installer, for example for v0.8.0:

```sh
curl -fL --proto "=https" --proto-redir "=https" -o install.sh \
  "https://github.com/borsTiHD/ssh-aliases/releases/download/v0.8.0/install.sh"
sh install.sh
```

## Automatic checks

Release builds check `version.json` of the latest
[GitHub release](https://github.com/borsTiHD/ssh-aliases/releases/latest)
before a valid SSH connection, unless disabled or a cached result applies. The request
has a two-second total timeout, including redirects and body reading.
HTTP caches are asked to revalidate.

The default endpoint is
`https://github.com/borsTiHD/ssh-aliases/releases/latest/download/version.json`.
GitHub redirects it to `release-assets.githubusercontent.com`, so a proxy or
firewall must allow HTTPS to both hosts. The GitHub API and its rate limits are
not involved.

Versions up to v0.7.1 check `https://borstihd.github.io/ssh-aliases/version.json`
instead. That file stays available and announces new releases as before.

A newer stable release produces a stderr notice showing installed version,
available version, a release link and, if this build can update itself, the
`ssha --update` command. Comparison is numeric:
`v0.10.0` is newer than `v0.9.0`. A stable `v1.0.0` supersedes `v1.0.0-rc.1`,
but an older stable release does not suggest downgrading a newer candidate.

Network, TLS, HTTP and JSON failures warn on stderr; SSH still proceeds and
its exit code is unchanged. Automatic checks do not run for:

- Help, version, `list`, `hosts`, `doctor` or `completion`.
- `init` without explicit opt-in.
- Invalid calls or unversioned development builds such as `dev`.

## Cache

The cache is `$XDG_CACHE_HOME/ssha/update-check.json`, or
`~/.cache/ssha/update-check.json` when `XDG_CACHE_HOME` is unset.

| Last result | Reused for | Behavior |
|---|---|---|
| Success | 4 hours | No request; an available-update notice is repeated on each applicable call |
| Failure | 30 minutes | No request and no repeated warning |

The installed version is compared again on each call, so installing an
update immediately clears the old notice. Changing `SSHA_UPDATE_URL`
invalidates the cached result. Cancellation is not cached as a failure.

The private cache directory uses `0700`; the file uses `0600` and is replaced
atomically. Unsafe ownership, symlinks, unreadable or invalid cache data,
oversized entries and implausible timestamps prevent reuse. Cache problems
do not prevent update checking or connecting.

To reset the default cache:

```sh
rm "$HOME/.cache/ssha/update-check.json"
```

If you set `XDG_CACHE_HOME`, remove its corresponding file instead.
No cache reset is needed after an ordinary binary upgrade.

## Offline use and endpoint overrides

Disable automatic and manual checks as well as `--update`:

```sh
export SSHA_NO_UPDATE_CHECK=1
```

The cache remains untouched. Only the value `1` disables checking.
To use a different public endpoint:

```sh
export SSHA_UPDATE_URL="https://your-server.example/version.json"
```

This also disables self-updates. Use HTTPS without embedded credentials. The request sends no token
or browser login. Release binaries have the public URL embedded; a build
without an embedded URL only checks when you set this variable.

## Shell startup

`ssha init bash|zsh` does not check by default, avoiding a possible two-second
delay on every shell start. To opt in, export the variable **before** the
hook in your local shell configuration:

```sh
export SSHA_INIT_UPDATE_CHECK=1
eval "$(ssha init zsh)"
```

The same success/failure cache applies. Only `1` enables this opt-in.
`SSHA_NO_UPDATE_CHECK=1` takes precedence.
Messages go to stderr, never into the generated hook.

See [environment reference](./reference/environment.md) for all variables.
