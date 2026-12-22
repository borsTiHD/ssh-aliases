# Updates

## Check and install

```sh
ssha --check-updates
```

This always requests fresh version metadata, regardless of the cache, and
updates the cache. It reports the manifest URL, installed version, detected
latest version, whether an update is available, and the release link. Missing
configuration or request failure causes an error; request errors include the
manifest URL.

**Nothing is downloaded or installed automatically.**
To update, repeat the [installation](./installation.md) for the newer release.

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
available version and a release link. Comparison is numeric:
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

Disable automatic and manual checks:

```sh
export SSHA_NO_UPDATE_CHECK=1
```

The cache remains untouched. Only the value `1` disables checking.
To use a different public endpoint:

```sh
export SSHA_UPDATE_URL="https://your-server.example/version.json"
```

Use HTTPS without embedded credentials. The request sends no token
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
