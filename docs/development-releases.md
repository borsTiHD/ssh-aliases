# Development and releases

## Testing locally without installing

`go run` builds and starts the CLI directly from the checkout. No installed
binary is needed:

```sh
go run ./cmd/ssha --help
go run ./cmd/ssha --version
go run ./cmd/ssha list
```

By default, `list` uses your real home directory and `XDG_CONFIG_HOME` if it is
set. For an isolated run with a temporary home directory:

```sh
tmp_home="$(mktemp -d)"
trap 'rm -rf "$tmp_home"' EXIT
HOME="$tmp_home" XDG_CONFIG_HOME= go run ./cmd/ssha list
```

You can also start the CLI directly to try an SSH connection:

```sh
go run ./cmd/ssha my-host
```

This call uses your real SSH configuration and connects to the given host.
Automated tests do not need a server: they use temporary home directories and
replace SSH with test processes.

```sh
test -z "$(gofmt -l cmd internal)"
go vet ./...
go test -race ./...
go build ./cmd/ssha
bash scripts/ci-build-release.sh v0.1.0
```

[CI](../.github/workflows/ci.yml) runs on every push to `main` and for every
pull request. It runs the format check, vet, race tests, build and an isolated
installation, and also checks the documentation scripts with `bun run docs:test`
and `bun run docs:typecheck`. It neither builds nor publishes the documentation.
Tests do not need a real server and replace SSH with processes. Remote shell
code is additionally executed in isolated temporary home directories. Bash and
Zsh are tested; if Zsh is missing locally, only that hook test is skipped. CI
installs Zsh.

## Installing from source

```sh
go install ./cmd/ssha
```

Without a checkout, use a published tag:

```sh
go install github.com/borsTiHD/ssh-aliases/cmd/ssha@vX.Y.Z
```

The binary is placed in `GOBIN` if set, otherwise in `$(go env GOPATH)/bin`, not
in `~/.local/bin`. That directory must be in `PATH`. Binaries built this way
contain no update address and only check for updates if `SSHA_UPDATE_URL` is set.

## Changing the connection lifecycle

[Connection lifecycle](website/connection.md) describes the visible behavior.
Changes to [session.go](../internal/ssha/session.go) must preserve these
properties:

- **Upload via stdin with `-T`:** Otherwise, `RequestTTY force` in
  `~/.ssh/config` would route the alias data through a pseudo-terminal and alter
  it.
- **Exclusive creation and size check:** The session file is newly created with
  `set -C`. Remote startup files that read stdin can consume alias data; only
  the size comparison reveals this. On an error or signal, the partial file is
  removed.
- **Self-deletion instead of a lock:** Bash reads a `--rcfile` completely before
  executing commands from it. The first line may therefore delete the file, and
  age-based cleanup only affects leftovers of aborted connections. The remote
  trap cleans up if Bash did not read the file, and preserves the exit status.
- **Age-based cleanup is best effort only:** It warns on errors but does not
  abort. All other preparation steps must succeed. No further SSH connection is
  opened after an error.
- **`LogLevel=ERROR` instead of `ssh -q`:** Preparation errors remain visible.
  The main connection keeps the normal SSH output.
- **Status lines without animation or cursor control:** Password and host-key
  prompts, banners and errors from OpenSSH remain usable.
- **No multiplexing options of our own:** SSH options belong in `~/.ssh/config`;
  `ssha doctor <host>` only evaluates them.
- **Signals:** HUP, INT and TERM are forwarded to the running OpenSSH process. If
  it does not exit, it is killed after two seconds.

## Build and release process

### Editing the user documentation locally

The public VitePress sources are located exclusively in `docs/website/`. All
other documents in `docs/` are repository documentation and are not published by
VitePress. The name `website` distinguishes the Markdown sources from the
VitePress `public` directory for static assets.
`docs/website/` is the only maintained user documentation.
Development documentation, ideas and plans stay outside this source directory.
An explicit page list and artifact check prevent them from being published.

With Go from `.tool-versions` and Bun 1.4.4:

```sh
bun install --frozen-lockfile
bun run docs:test
bun run docs:check
bun run docs:preview
```

`docs:check` includes the type check, static build and a check of all internal
links including fragments. `docs:dev` starts the preview with hot reload;
`docs:build` creates the checked static output.
If the private input `build/docs-release.json` is missing, a local call
automatically generates clearly marked sample data using Go.
Run `bun run docs:prepare` to generate it again.
The sample downloads under `example.invalid` do not exist.
Such defaults are explicitly forbidden in CI.

The installation page uses a VitePress `code-group` for manual amd64/arm64
installation and the auto-detecting installer. The trust notice remains visible
outside the tabs. A native details element offers the same commands without
JavaScript; both views are generated by the same Go command generators.

VitePress is installed via `vitepress@next`; `bun.lock` currently pins
`2.0.0-alpha.21` and all transitive dependencies. The lockfile is updated
deliberately, not with every release. Bun runs VitePress directly; Node.js is not
needed for the tested build configuration.
In CI, `oven-sh/setup-bun` installs the Bun version from `.tool-versions`.

### Combined publication

[scripts/ci-build-release.sh](../scripts/ci-build-release.sh) builds static Linux amd64/arm64
binaries, embeds the tag version via `-ldflags`, and creates archives with
SHA-256 checksums in `dist/`. The archives are reproducible: the same commit and
Go version produce bit-identical archives and checksums
(see [Rebuilding a release](#rebuilding-a-release)).

Pushed `v*` tags start the [Release](../.github/workflows/release.yml) workflow:

1. `check` runs the complete CI as a reusable workflow.
2. `build` only accepts tags of the form `vMAJOR.MINOR.PATCH[-prerelease]`,
   requires the repository variable `SSHA_UPDATE_URL`, builds with `ci-build-release.sh`
   and stores `dist/` as a workflow artifact.
3. `release` checks the archives against their SHA-256 file and uses
   `gh release create --verify-tag` to create the GitHub release for the
   existing tag, with both archives and the checksum file as assets. Tags
   containing `-` are marked as prereleases. The release assets are independent
   of the retention period of the workflow artifacts.
4. `docs-input`, `docs-build` and `pages` follow for stable tags only.

After a stable release, the `pages` job publishes a responsive download page,
`version.json` (still only the version number and release link) and `install.sh`
to GitHub Pages, plus the two Linux archives and the SHA-256 file under
`downloads/` (archives and checksums only). The user documentation is published
alongside under `docs/`; the home page links to it. Only the files of the latest
stable release are published, no development builds.

Using the run's `GITHUB_TOKEN`, the job determines the numerically highest stable
version across all result pages of the GitHub Releases API. Drafts, prereleases,
tags with a prerelease suffix and releases with a future publication date are
ignored. Subsequent pages from the `Link` header must be on the same API host.
The release link in `version.json` comes from `html_url` and is only accepted if
it points exactly to the release page of this tag in this repository. The job
then downloads the assets without a token from
`https://github.com/<owner>/<repo>/releases/download/<tag>/`. It follows
redirects to GitHub's asset storage over HTTPS only. Before publication, it
checks both archives against their SHA-256 file.
Missing files, download errors or mismatching checksums abort publication; there
are no download buttons for unverified or missing files. The token is only used
for API requests, is never passed to redirects, and is stored neither in the page
nor in download files.

Even a re-run for an older tag must not roll back downloads or documentation. It
therefore aborts explicitly if a different release is the highest stable one.
Prerelease tags create a GitHub release marked as a prerelease but do not change
the Pages publication.

After `release`, `docs-input` creates the private release input from the same
highest stable version. The documentation must come from the commit of its tag
(`GITHUB_REF_TYPE=tag`, `GITHUB_REF_NAME`, `GITHUB_SHA`).
`docs-build` installs with `bun install --frozen-lockfile`, checks the
documentation and passes on only the static output and `build/docs.json` with the
tag, commit, Pages base and file checksums. Both jobs run only for stable
releases, never for branch pushes, pull requests or prereleases.

The final `pages` job first checks that `SSHA_UPDATE_URL` points exactly to
`version.json` under the Pages address reported by `actions/configure-pages`. It
then verifies the origin and checksums of the documentation, creates a fresh
staging directory for the complete website and copies the documentation only to
`public/docs/`. This directory is renamed to `public/` only after the download
and content checks have succeeded.
The highest stable version is queried again immediately before completion. Only
then do `actions/upload-pages-artifact` and `actions/deploy-pages` upload the
site in the same job. The artifact is named `github-pages-<attempt>`, so that a
re-run does not create a second artifact with the same name. Before the
deployment, a step waits until the artifact appears in the run's artifact list;
right after the upload, it is sometimes not visible there yet. Errors prevent
publication; old artifacts, sample data, caches and private inputs are not
published. `version.json` still contains only `version` and `release_url`.

Preparation and deployment are deliberately in one job with the concurrency group
`pages` (`cancel-in-progress: false`), which the bootstrap also uses. This
prevents an older run from publishing between the preparation and deployment of a
newer one. GitHub keeps at most one waiting run per group and replaces it with a
newer one. This is intended, because only the highest stable release may be
published anyway.

The download page needs no external fonts, scripts or CSS services. Download
links and commands also work without JavaScript; architecture selection and the
copy button are optional browser enhancements.
The theme switch offers **System**, **Light** and **Dark**. By default, the page
follows the system color scheme and also reacts to changes. A manual selection is
stored locally in the browser; **System** removes it again. Without JavaScript,
the page also follows the system. If browser storage is blocked, the switch still
works for the current page and shows a notice when saving fails.
The copyable instructions contain HTTPS download commands using `curl` for the
selected archive and the checksum file. They use the Pages address from
`SSHA_UPDATE_URL` (or, during the bootstrap, `SSHA_PAGES_URL` from
`actions/configure-pages`), then verify the files and install to `~/.local/bin`.
If a download or the check fails, installation does not continue. The commands
require `curl` and are run in a separate download directory, without `sudo` or
`curl | sh`. PATH and the voluntary Bash/Zsh integration are explained
separately.
In addition, `install.sh` is generated for exactly the same release and offered
on the page through an optional one-liner with its own copy button. The one-liner
runs the script directly through a pipe; installation only starts with the
function call at the end of the script. A visible notice explains the trust this
requires. Without a stable release, no installer is published and no one-liner is
shown.

## Repeating a publication

There is no Pages deployment from branch pushes: deploying only the download page
would remove the documentation published alongside it. Corrections to the
website, installer or documentation appear with the next stable release.

To redeploy the highest stable release that has already been published, open its
run under **Actions > Release** and repeat the `docs-input` job with **Re-run this
job**. GitHub then also re-runs the dependent jobs `docs-build` and `pages`; this
is also the right approach after the artifacts have expired (7 days). If only
`pages` failed and the artifacts still exist, **Re-run failed jobs** is
sufficient. Do not use **Re-run all jobs**: `release` fails because the release
already exists. A run of an older tag is not a substitute.

## One-time setup on GitHub

1. The repository must be public. Pages from private repositories requires a paid
   plan, and release assets of private repositories cannot be downloaded without
   signing in.
2. **Settings > Pages > Build and deployment > Source:** **GitHub Actions**.
3. **Settings > Environments > github-pages > Deployment branches and tags:**
   allow the tag rule `v*` in addition to `main`. Otherwise, the environment only
   permits deployments from the default branch, and the `pages` job of a release
   tag is rejected.
4. **Settings > Secrets and variables > Actions > Variables:** create the
   repository variable
   `SSHA_UPDATE_URL=https://borstihd.github.io/ssh-aliases/version.json`.
   The variable is public and not a secret. Release builds abort explicitly if it
   is missing or empty; the `build` job logs the effective value as
   `SSHA_UPDATE_URL=...` before the build. The build script only accepts
   `https://` URLs made up of ASCII letters, digits and `.`, `_`, `~`, `%`, `/`,
   `-`, optionally with a port and a query of the same characters plus `=`. User
   information, fragments and shell metacharacters such as `$`, `(`, `;`, `&` or
   quotation marks are rejected. `ssha-pages` applies the same rule to
   `SSHA_UPDATE_URL` and `SSHA_PAGES_URL`, because the address is embedded in the
   copyable shell commands and `install.sh`. The URL must point to
   `/version.json`, not to the download home page; the `pages` job checks this
   against the actual Pages address. Keep the address permanently, otherwise
   installed clients will not learn about new releases.
5. **Settings > Actions > General > Workflow permissions:** **Read repository
   contents and packages permissions** as the default; jobs request further
   permissions themselves. Actions must not create or approve pull requests.
6. **Settings > Advanced Security:** enable secret scanning with push protection,
   Dependabot alerts and security updates, and **Private vulnerability
   reporting** (see [SECURITY.md](../SECURITY.md)). Dependabot version updates are
   configured in [.github/dependabot.yml](../.github/dependabot.yml). CodeQL
   (default setup) is optional.
7. **Settings > General > Releases:** **Enable release immutability** is
   recommended. `gh release create` uploads the assets to a draft and only
   publishes it afterwards; the tag and assets can then no longer be changed.
8. **Settings > Rules > Rulesets:** a branch ruleset for `main` (status checks
   **Go checks** and **Documentation scripts** required, no force pushes, no
   deletion) and a tag ruleset for `refs/tags/v*` (no updates or deletion,
   creation by maintainers only).
9. Start the workflow on `main` under **Actions > Release > Run workflow**. The
   `bootstrap` job publishes a home page without downloads. Then open
   `https://borstihd.github.io/ssh-aliases/` without signing in.
10. Publish a stable tag as described below. Then check the manifest URL, for
    example with
    `curl --fail --location https://borstihd.github.io/ssh-aliases/version.json`.
    The response must be JSON with `version` and `release_url`.

The bootstrap only runs when started manually on `main`. It, too, determines the
highest stable release version before every publication: if a release already
exists, it aborts and refers to that release's complete run. It must not replace
the documentation with a download page alone. API errors abort the job and are not
treated as a missing release.

Without a stable release, the bootstrap publishes a home page with the release
status but without download buttons or installation commands; `version.json` and
the release documentation deliberately do not exist yet. No fictitious version
number is published. The file follows with the first stable release.

Until the first successful stable Pages publication, a release binary may already
be installed; its update check may then still warn about an unreachable endpoint.
The workflow puts no tokens into the public Pages files or the binary.

## Publishing a tag

Use [scripts/release.sh](../scripts/release.sh) on an up-to-date `main`:

```sh
scripts/release.sh                  # show help
scripts/release.sh --dry-run minor  # run the checks only
scripts/release.sh patch            # or minor, major
```

The script derives the next version from the highest stable tag on `origin`,
shows it together with the commits since the last release, and creates and pushes
the tag only after confirmation. It stops beforehand if:

- another branch is checked out or the working tree is not clean,
- `main` is behind, ahead of or diverged from `origin/main`,
- there are no commits since the last release,
- the tag already exists locally or a dry-run push is rejected,
- the CI run for the commit is still in progress or did not succeed. If the
  GitHub API returns no status, the script only prints a warning. Anonymous
  requests are limited per IP address; set `GITHUB_TOKEN` to avoid that limit.

A dry-run push checks access to the repository, but not GitHub rulesets. If the
actual push is rejected, the script removes the local tag again. The tag is
annotated, and signed if `tag.gpgSign` is set.

Prerelease tags are created manually on the desired commit of `main`, which must
already be pushed:

```sh
git tag -a -m "ssha v0.8.0-rc.1" v0.8.0-rc.1
git push origin v0.8.0-rc.1
```

The workflow files must be included in that commit. Do not create a release in
the GitHub interface or enter release notes in advance: the workflow creates the
release. An existing release for the same tag makes the `release` job fail. The
workflow only uses the automatically provided `GITHUB_TOKEN`; a personal access
token is not required. Do not delete published releases or their assets, so that
download links and `release_url` remain valid.

Locally installed development builds without an embedded tag report the Go module
version from the build information, if available (with a dirty marker where
applicable), otherwise `dev`. Versioned release builds report the embedded tag.
`ci-build-release.sh` does not create a tag and publishes nothing when called locally; only
the release workflow publishes.

## Rebuilding a release

`ci-build-release.sh` creates deterministic archives:

- Timestamps in the archive are the commit time (`git log -1 --format=%ct`) or a
  given `SOURCE_DATE_EPOCH`. Without a Git checkout and without
  `SOURCE_DATE_EPOCH`, the script aborts.
- Owner and group are `0/0` without names, and the modes are `0755` for `ssha`
  and `0644` for `README.md`, regardless of umask and checkout.
- `gzip -n` stores neither file name nor time.
- `GOAMD64=v1`, `GOARM64=v8.0` and an empty `GOFLAGS` are fixed, so that your own
  environment does not change the machine code.

This allows a published release to be verified independently. Up to v0.7.1, the
build script in the tag is still called `scripts/release.sh`:

```sh
git clone https://github.com/borsTiHD/ssh-aliases.git ssha-rebuild && cd ssha-rebuild
git checkout vX.Y.Z
go version    # must match the Go version of the release build (.tool-versions)
SSHA_UPDATE_URL='https://borstihd.github.io/ssh-aliases/version.json' bash scripts/ci-build-release.sh vX.Y.Z
curl -fLO https://github.com/borsTiHD/ssh-aliases/releases/download/vX.Y.Z/ssha_vX.Y.Z_SHA256SUMS
diff dist/ssha_vX.Y.Z_SHA256SUMS ssha_vX.Y.Z_SHA256SUMS
```

Requirements for a bit-identical rebuild:

- **The same Go version** as in CI (`golang` in `.tool-versions`, which
  `actions/setup-go` reads). Other Go versions produce different binaries.
- **The same `SSHA_UPDATE_URL`**, because it is embedded in the binary. The value
  is in the log of the `build` job.
- **A clean checkout of the tag.** Go embeds the commit and modification status
  (`vcs.revision`, `vcs.modified`); local changes result in a different binary.
- **GNU tar and gzip.** GNU tar 1.35 with gzip 1.12 or 1.13 produces identical
  archives. The `ubuntu-latest` runner provides the versions of its runner image.

`TestReleaseArchivesAreReproducible` in `cmd/ssha-pages` covers the archive format
without compiling.

## Pinned actions

All actions in [.github/workflows/](../.github/workflows/) are pinned by full
commit SHA, with the release version as a comment, such as
`actions/checkout@<sha> # v7.0.1`. Version tags of actions can be moved; a commit
SHA cannot. Go and Bun come from [.tool-versions](../.tool-versions) via
`go-version-file: .tool-versions` and `bun-version-file: .tool-versions`. Release
jobs do not use caches.
`TestWorkflowActionsArePinned` in `cmd/ssha-pages` enforces the pins, a consistent
version per action and complete versions in `.tool-versions`. Bun must also match
`packageManager` in `package.json`. `TestWorkflowsAvoidExpressionInjection`
forbids `${{ … }}` in `run` blocks; values such as the tag name only reach scripts
through `env`.

| Action | Jobs |
|---|---|
| `actions/checkout` | all except `release` |
| `actions/setup-go` | `go`, `build`, `docs-input`, `pages`, `bootstrap` |
| `oven-sh/setup-bun` | `docs`, `docs-build` |
| `actions/upload-artifact`, `actions/download-artifact` | `build`, `release`, `docs-input`, `docs-build`, `pages` |
| `actions/configure-pages`, `actions/upload-pages-artifact`, `actions/deploy-pages` | `pages`, `bootstrap` |

Dependabot proposes new action versions weekly and updates the SHA and comment
together. Check the action's release notes before merging. For a Go or Bun update,
adjust `.tool-versions` (for Bun, also `packageManager` in `package.json`). GitHub
updates the `ubuntu-latest` runner and the preinstalled `gh`; they are not pinned.

After changes to the workflows, the release path can be tested with a prerelease
tag such as `v0.7.1-rc.1`. It creates a GitHub release marked as a prerelease and
does not change the Pages publication.

## Before productive use

**Outstanding manual SSH acceptance:** Without an approved test host, real
authentication with an agent/SSH configuration, terminal/prompt, interactive
input, Ctrl-C, remote Bashrc/overrides, normal `exit`, cleanup after an abort and
server-dependent banner/MOTD output have not been conclusively tested.
These points must be checked on an authorized test host before approval for
productive use. In addition to the cross-build, native arm64 execution must be
checked on suitable hardware.
