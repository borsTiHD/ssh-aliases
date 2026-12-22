# Repository Guidelines

## Build, test, and lint

Use Go 1.27.2 or newer. The CI checks and corresponding local commands are:

```sh
test -z "$(gofmt -l cmd internal)"
go vet ./...
go test -race ./...
go build ./cmd/ssha
install_dir="$(mktemp -d)"
GOBIN="$install_dir" go install ./cmd/ssha
"$install_dir/ssha" --version
```

Run one package's tests with `go test ./internal/ssha`, or target one test with
`go test ./internal/ssha -run '^TestResolveTarget$'`. For other packages, use
`./internal/update`, `./internal/release`, or `./cmd/ssha` in the same command.
Tests use temporary files, fake SSH executables, local HTTP test servers,
and isolated shells; they do not require a real SSH host. Zsh-specific checks
are skipped when Zsh is unavailable (CI installs it).

## Architecture

- `cmd/ssha` is the executable entry point. It wires signals, standard I/O,
  build version, and optional update-check configuration into `internal/ssha`.
- `internal/ssha` implements the CLI, alias-source selection/listing, and
  connection lifecycle. Connections assemble only remote-relevant alias
  files in memory, upload them over stdin of the preparation `ssh` call into
  a private per-session remote file (size-checked), then start an interactive
  remote Bash in a second `ssh` call. No local session file is written; remote
  cleanup and signal/exit-status handling are part of this lifecycle.
- `internal/update` owns version parsing, update checks with their private
  result cache (`~/.cache/ssha/update-check.json` or under `XDG_CACHE_HOME`), and
  the self-update: `Installer` verifies the checksum, starts the new binary once
  and replaces the installed one atomically. It only runs on user request, never
  uses elevated rights and keeps the old binary on every error.
- GitHub Releases is the only source for downloads, `install.sh` and update
  checks (`version.json`). `scripts/ci-build-release.sh` builds all five assets;
  their unversioned names are permanent, because installed binaries and the
  website use `releases/latest/download/<asset>`.
  `scripts/ci-publish-release.sh` validates them and creates the release.
  `scripts/release.sh` checks `main` and pushes the next release tag.
- `docs/home/index.html` (static download page) and `docs/website/` (VitePress)
  form the GitHub Pages site. Downloads and commands are static; only version
  details are loaded in the browser from the GitHub API, with a fallback.
- `.github/workflows/ci.yml` runs format, vet, race-test, build, and
  installed-binary smoke checks plus the documentation tests and build on
  pushes to `main` and pull requests. `.github/workflows/release.yml` reuses it
  for `v*` tags, creates the GitHub release, verifies the latest release and
  calls `.github/workflows/pages.yml`, which can also be run manually on `main`.
- `internal/release` contains only tests: release scripts, installation
  commands, website links, SHA-pinned actions, per-job permissions, and no
  `${{ }}` in `run` blocks.

See [README.md](../README.md) for the overview. `docs/website/` is the only
maintained user documentation: CLI behavior is in
[commands.md](../docs/website/commands.md), alias-file order in
[aliases.md](../docs/website/aliases.md), the connection lifecycle in
[connection.md](../docs/website/connection.md), and runtime requirements and
installation in [installation.md](../docs/website/installation.md). Update it
with every behavior change. Building from source, connection invariants, and
release/Pages setup are in
[docs/development-releases.md](../docs/development-releases.md).
Ideas for possible extensions are in [docs/ideas/](../docs/ideas/). Local,
unversioned implementation plans may exist in `docs/plans/`; if present,
check them before related changes and update an item's status when it is
implemented.

## Codebase conventions

- Follow Go naming conventions: exported identifiers use PascalCase and
  unexported identifiers use mixedCaps, including constants (for example
  `checkTimeout`, never `CHECK_TIMEOUT`). This Go rule takes precedence over
  any general instruction that asks for ALL_CAPS constants. Wrap and return
  errors from package code; report them once at the CLI boundary.
- Keep CLI behavior in `ssha.App`; its input/output, home directory, version,
  and update checker are injectable so tests can exercise behavior without
  changing the real environment.
- Alias inputs are trusted shell source, but listing and assembling them must
  not execute them. `ssha list` intentionally recognizes only simple
  single-line alias assignments; it is not a shell parser.
- Alias sources live in `$XDG_CONFIG_HOME/ssha/` (an empty or relative value
  means `~/.config/ssha/`, without mixing both). `App.configHome`, the
  `ssha init` hook and both completion scripts implement this rule
  separately; keep them in sync. There is no fallback to legacy paths.
- The entered SSH target is validated before it is used. Its host portion,
  not a resolved hostname or username, selects the host-specific alias file.
  SSH connection options belong in `~/.ssh/config`; the CLI does not forward
  arbitrary options.
- Remote session files and the remote cache have ownership, mode, symlink,
  and cleanup checks. The uploaded session file deletes itself in its first
  line, relying on Bash reading a `--rcfile` completely first, so sessions
  need no lock; stale cleanup is purely age-based. Alias source files, by contrast, may be symlinks to
  regular files (dotfile setups); connection, listing, and `doctor` must treat
  them consistently. Preserve remote trap cleanup and the original process
  status when changing connection behavior.
- Keep update and release traffic HTTPS-only. The CLI and installer send no
  credentials and must not use the GitHub API, whose anonymous rate limit is
  shared per IP address. Release assets are checked against their SHA-256 file
  before `gh release create`. Binaries up to v0.7.1 check `version.json` on
  GitHub Pages; the Pages workflow must keep publishing that copy.
- Prefer the existing test seams: `t.TempDir`, fake executables on `PATH`,
  `httptest` servers, and shell execution in temporary homes. Add regression
  tests alongside the package behavior being changed.
