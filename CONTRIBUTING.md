# Mitwirken

Beiträge sind willkommen. Für größere Änderungen bitte zuerst ein Issue
eröffnen, damit Ansatz und Umfang vorab geklärt werden können.
Sicherheitslücken bitte nicht öffentlich melden, sondern wie in
[SECURITY.md](SECURITY.md) beschrieben.

## Entwicklungsumgebung

Benötigt werden Linux (einschließlich WSL), OpenSSH sowie Go und Bun in den
Versionen aus [.tool-versions](.tool-versions). Bun ist nur für die
Endnutzer-Doku unter [docs/website/](docs/website/) nötig. Zsh ist optional;
fehlt es, werden nur die Zsh-spezifischen Tests übersprungen.

Einen Überblick über Architektur und Konventionen geben die
[Repository-Richtlinien](.github/copilot-instructions.md). Lokales Testen,
Doku-Build und Release-Ablauf beschreibt
[Entwicklung und Releases](docs/development-releases.md).

## Prüfungen vor einem Pull Request

Dieselben Prüfungen laufen in der [CI](.github/workflows/ci.yml):

```sh
test -z "$(gofmt -l cmd internal)"
go vet ./...
go test -race ./...
go build ./cmd/ssha
install_dir="$(mktemp -d)"
GOBIN="$install_dir" go install ./cmd/ssha
"$install_dir/ssha" --version
```

Bei Änderungen an der Doku oder an `scripts/` zusätzlich:

```sh
bun install --frozen-lockfile
bun run docs:test
bun run docs:check
```

Die Tests benötigen keinen echten SSH-Host. Neue Funktionen und
Fehlerkorrekturen brauchen Tests im betroffenen Paket; nutze dafür die
vorhandenen Hilfsmittel wie `t.TempDir`, Fake-Programme im `PATH` und
`httptest`-Server.

## Commits und Pull Requests

- Commit-Nachrichten folgen [Conventional Commits](https://www.conventionalcommits.org/),
  zum Beispiel `fix(update): reject foreign release URLs` oder
  `docs: describe the GitHub release setup`.
- Ein Pull Request behandelt ein Thema. Verhaltensänderungen aktualisieren die
  Nutzerdoku in `docs/website/` und bei Bedarf die Entwicklungsdoku in `docs/`.
- GitHub Actions werden per vollständigem Commit-SHA mit Versionskommentar
  gepinnt; `TestWorkflowActionsArePinned` prüft das.
- Mit deinem Beitrag stimmst du zu, dass er unter der [MIT-Lizenz](LICENSE)
  veröffentlicht wird.
