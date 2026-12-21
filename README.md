# ssh-aliases

[![Latest release](https://img.shields.io/github/v/release/borsTiHD/ssh-aliases)](https://github.com/borsTiHD/ssh-aliases/releases)

> **Einfache Installation für die normale Nutzung:** [ssha herunterladen und installieren](https://borstihd.github.io/ssh-aliases/)

`ssha` ist ein eigenständiges Go-CLI, das lokale Alias-Dateien pro Verbindung
in eine interaktive Remote-Bash lädt. OpenSSH übernimmt Verbindung,
SSH-Agent, Authentifizierung, Host-Key-Prüfung und Terminalverwaltung. Auf
dem Ziel wird weder ein Binary noch ein dauerhafter Lade-Hook installiert.

## Schnellstart

Voraussetzungen: Linux (einschliesslich WSL), OpenSSH (`ssh`) und
für den Build Go 1.27.2 oder neuer. macOS und natives Windows werden in
Version 1 nicht unterstützt. Weitere lokale und Remote-Voraussetzungen stehen
in der [Installationsanleitung](docs/installation.md).

```sh
go install ./cmd/ssha
ssha server-a
ssha list
ssha hosts
ssha --help
```

SSH-Verbindungsoptionen wie Port, Benutzer, `IdentityFile` und `ProxyJump`
werden in `~/.ssh/config` konfiguriert. `ssha` reicht keine beliebigen
SSH-Optionen weiter.

## Dokumentation

- [Installation, Voraussetzungen und optionale Shell-Integration](docs/installation.md)
- [Befehle, Alias-Dateien, Hostliste und Completion](docs/usage.md)
- [Automatische und manuelle Update-Prüfung](docs/updates.md)
- [Verbindungsablauf, Cleanup und Fehlerbehandlung](docs/connection.md)
- [Entwicklung, Tests, Releases und GitHub Pages](docs/development-releases.md)
- [Ideen und Konzepte für mögliche Erweiterungen](docs/ideas/README.md)
- [Mitwirken](CONTRIBUTING.md) und [Sicherheitslücken melden](SECURITY.md)

## Entwicklung

Die neue englische Endnutzer-Doku wird aus [docs/website/](docs/website/) mit
VitePress und Bun gebaut und beim nächsten stabilen Release parallel zur
Download-Seite veröffentlicht. Lokaler Build und Vorschau stehen unter
[Entwicklung und Releases](docs/development-releases.md#endnutzer-dokumentation-lokal-bearbeiten).
Die bisherigen Nutzerlinks bleiben bis zur ersten erfolgreichen
Veröffentlichung erhalten.

## Lokal ohne Installation

`go run` baut und startet das CLI direkt aus dem Checkout. Ein installiertes
Binary ist dafür nicht nötig:

```sh
go run ./cmd/ssha --help
go run ./cmd/ssha --version
go run ./cmd/ssha list
go run ./cmd/ssha hosts
```

## Tests ausführen

Die CI-Prüfungen lokal ausführen:

```sh
test -z "$(gofmt -l cmd internal)"
go vet ./...
go test -race ./...
go build ./cmd/ssha
```

## Lizenz

MIT, siehe [LICENSE](LICENSE).
