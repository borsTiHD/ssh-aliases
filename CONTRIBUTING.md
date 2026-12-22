# Contributing

Contributions are welcome. For larger changes, please open an issue first so
that the approach and scope can be agreed in advance. Do not report security
vulnerabilities publicly; follow [SECURITY.md](SECURITY.md) instead.

## Development environment

You need Linux (including WSL), OpenSSH, and the Go and Bun versions from
[.tool-versions](.tool-versions). Bun is only needed for the user documentation
in [docs/website/](docs/website/). Zsh is optional; without it, only the
Zsh-specific tests are skipped.

The [repository guidelines](.github/copilot-instructions.md) give an overview
of the architecture and conventions. Local testing, the documentation build and
the release process are described in
[Development and releases](docs/development-releases.md).

## Checks before a pull request

The same checks run in [CI](.github/workflows/ci.yml):

```sh
test -z "$(gofmt -l cmd internal)"
go vet ./...
go test -race ./...
go build ./cmd/ssha
install_dir="$(mktemp -d)"
GOBIN="$install_dir" go install ./cmd/ssha
"$install_dir/ssha" --version
```

For changes to the documentation or `scripts/`, also run:

```sh
bun install --frozen-lockfile
bun run docs:test
bun run docs:build
```

The tests do not need a real SSH host. New features and bug fixes need tests in
the affected package; use the existing helpers such as `t.TempDir`, fake
executables on `PATH` and `httptest` servers.

## Commits and pull requests

- Commit messages follow [Conventional Commits](https://www.conventionalcommits.org/),
  for example `fix(update): reject foreign release URLs` or
  `docs: describe the GitHub release setup`.
- A pull request covers one topic. Behavior changes update the user
  documentation in `docs/website/` and, where needed, the development
  documentation in `docs/`.
- GitHub Actions are pinned by full commit SHA with a version comment;
  `TestWorkflowActionsArePinned` checks this.
- By contributing, you agree that your contribution is published under the
  [MIT License](LICENSE).
