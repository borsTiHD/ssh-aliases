# ssh-aliases

[![Latest release](https://img.shields.io/github/v/release/borsTiHD/ssh-aliases)](https://github.com/borsTiHD/ssh-aliases/releases)

> **Just want to use it?** [Download and install ssha](https://borstihd.github.io/ssh-aliases/)

`ssha` is a standalone Go CLI that loads local alias files into an interactive
remote Bash for each connection. OpenSSH handles the connection, SSH agent,
authentication, host-key checks and terminal. Neither a binary nor a permanent
loading hook is installed on the server.

## Quickstart

You need Linux (including WSL) with OpenSSH, and Bash on the server. macOS and
native Windows are not supported. After the
[installation](https://borstihd.github.io/ssh-aliases/docs/installation.html):

```sh
mkdir -p ~/.config/ssha
echo "alias ll='ls -la'" >> ~/.config/ssha/shared
ssha server-a
```

`ssha list` shows the aliases it finds, `ssha hosts` the hosts from your SSH
configuration, and `ssha --help` all commands. Configure SSH connection options
such as port, user, `IdentityFile` and `ProxyJump` in `~/.ssh/config`. `ssha`
does not forward arbitrary SSH options.

## Documentation

The full user documentation is at
<https://borstihd.github.io/ssh-aliases/docs/>:

- [Installation and requirements](https://borstihd.github.io/ssh-aliases/docs/installation.html)
- [Quickstart](https://borstihd.github.io/ssh-aliases/docs/quickstart.html)
- [Alias files and loading order](https://borstihd.github.io/ssh-aliases/docs/aliases.html)
- [Commands](https://borstihd.github.io/ssh-aliases/docs/commands.html)
- [Troubleshooting](https://borstihd.github.io/ssh-aliases/docs/troubleshooting.html)

## Development

The source code is at <https://github.com/borsTiHD/ssh-aliases>. Building
requires Go 1.27.2 or newer; `go install ./cmd/ssha` installs the CLI from a
checkout.

- [Development, tests, releases and GitHub Pages](docs/development-releases.md)
- [User documentation sources](docs/website/)
- [Ideas and concepts for possible extensions](docs/ideas/README.md)
- [Contributing](CONTRIBUTING.md) and [reporting security issues](SECURITY.md)

### Run without installing

`go run` builds and starts the CLI directly from the checkout. No installed
binary is needed:

```sh
go run ./cmd/ssha --help
go run ./cmd/ssha --version
go run ./cmd/ssha list
go run ./cmd/ssha hosts
```

### Run the tests

Run the CI checks locally:

```sh
test -z "$(gofmt -l cmd internal)"
go vet ./...
go test -race ./...
go build ./cmd/ssha
```

## License

MIT, see [LICENSE](LICENSE).
