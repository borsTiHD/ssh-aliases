# ssh-aliases

[![Latest release](https://img.shields.io/github/v/release/borsTiHD/ssh-aliases)](https://github.com/borsTiHD/ssh-aliases/releases)

> **Einfache Installation für die normale Nutzung:** [ssha herunterladen und installieren](https://borstihd.github.io/ssh-aliases/)

`ssha` ist ein eigenständiges Go-CLI, das lokale Alias-Dateien pro Verbindung
in eine interaktive Remote-Bash lädt. OpenSSH übernimmt Verbindung,
SSH-Agent, Authentifizierung, Host-Key-Prüfung und Terminalverwaltung. Auf
dem Ziel wird weder ein Binary noch ein dauerhafter Lade-Hook installiert.

## Schnellstart

Voraussetzungen sind Linux (einschließlich WSL) mit OpenSSH und auf dem
Zielserver Bash. macOS und natives Windows werden nicht unterstützt. Nach der
[Installation](https://borstihd.github.io/ssh-aliases/docs/installation.html):

```sh
mkdir -p ~/.config/ssha
echo "alias ll='ls -la'" >> ~/.config/ssha/shared
ssha server-a
```

`ssha list` zeigt die gefundenen Aliase, `ssha hosts` die Hosts aus der
SSH-Konfiguration und `ssha --help` alle Befehle. SSH-Verbindungsoptionen wie
Port, Benutzer, `IdentityFile` und `ProxyJump` werden in `~/.ssh/config`
konfiguriert. `ssha` reicht keine beliebigen SSH-Optionen weiter.

## Dokumentation

Die vollständige Nutzerdoku (Englisch) steht unter
<https://borstihd.github.io/ssh-aliases/docs/>:

- [Installation und Voraussetzungen](https://borstihd.github.io/ssh-aliases/docs/installation.html)
- [Erste Schritte](https://borstihd.github.io/ssh-aliases/docs/quickstart.html)
- [Alias-Dateien und Ladereihenfolge](https://borstihd.github.io/ssh-aliases/docs/aliases.html)
- [Befehle](https://borstihd.github.io/ssh-aliases/docs/commands.html)
- [Fehlerbehebung](https://borstihd.github.io/ssh-aliases/docs/troubleshooting.html)

## Entwicklung

Der Quellcode liegt unter <https://github.com/borsTiHD/ssh-aliases>. Zum Bauen
ist Go 1.27.2 oder neuer nötig; `go install ./cmd/ssha` installiert das CLI
aus dem Checkout.

- [Entwicklung, Tests, Releases und GitHub Pages](docs/development-releases.md)
- [Quellen der Nutzerdoku](docs/website/)
- [Ideen und Konzepte für mögliche Erweiterungen](docs/ideas/README.md)
- [Mitwirken](CONTRIBUTING.md) und [Sicherheitslücken melden](SECURITY.md)

### Lokal ohne Installation

`go run` baut und startet das CLI direkt aus dem Checkout. Ein installiertes
Binary ist dafür nicht nötig:

```sh
go run ./cmd/ssha --help
go run ./cmd/ssha --version
go run ./cmd/ssha list
go run ./cmd/ssha hosts
```

### Tests ausführen

Die CI-Prüfungen lokal ausführen:

```sh
test -z "$(gofmt -l cmd internal)"
go vet ./...
go test -race ./...
go build ./cmd/ssha
```

## Lizenz

MIT, siehe [LICENSE](LICENSE).
