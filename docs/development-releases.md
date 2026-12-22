# Entwicklung und Releases

## Lokal ohne Installation testen

`go run` baut und startet das CLI direkt aus dem Checkout. Ein installiertes
Binary ist dafür nicht nötig:

```sh
go run ./cmd/ssha --help
go run ./cmd/ssha --version
go run ./cmd/ssha list
```

`list` verwendet standardmäßig dein echtes Home-Verzeichnis und ein
gesetztes `XDG_CONFIG_HOME`. Für einen isolierten Lauf mit einem temporären
Home-Verzeichnis:

```sh
tmp_home="$(mktemp -d)"
trap 'rm -rf "$tmp_home"' EXIT
HOME="$tmp_home" XDG_CONFIG_HOME= go run ./cmd/ssha list
```

Zum Ausprobieren einer SSH-Verbindung kannst du das CLI ebenso direkt starten:

```sh
go run ./cmd/ssha mein-host
```

Dieser Aufruf verwendet deine echte SSH-Konfiguration und verbindet sich mit
dem angegebenen Host. Für automatisierte Tests ist kein Server nötig: Die
Tests verwenden temporäre Home-Verzeichnisse und ersetzen SSH durch
Test-Prozesse.

```sh
test -z "$(gofmt -l cmd internal)"
go vet ./...
go test -race ./...
go build ./cmd/ssha
bash scripts/release.sh v0.1.0
```

Die [CI](../.github/workflows/ci.yml) läuft bei jedem Push auf `main` und
für jeden Pull Request. Sie führt Formatprüfung, Vet, Race-Tests, Build und
isolierte Installation aus und prüft zusätzlich die Doku-Skripte mit
`bun run docs:test` und `bun run docs:typecheck`. Die Doku wird dabei weder
gebaut noch veröffentlicht. Tests benötigen keinen echten Server und ersetzen
SSH durch Prozesse. Remote-Shell-Code wird zusätzlich in isolierten
temporären Home-Verzeichnissen ausgeführt. Bash und Zsh werden getestet;
fehlt lokal Zsh, wird nur dieser Hook-Test übersprungen. In CI wird Zsh
installiert.

## Aus dem Quellcode installieren

```sh
go install ./cmd/ssha
```

Ohne Checkout geht es mit einem veröffentlichten Tag:

```sh
go install github.com/borsTiHD/ssh-aliases/cmd/ssha@vX.Y.Z
```

Das Binary landet in `GOBIN`, falls gesetzt, sonst in
`$(go env GOPATH)/bin`, nicht in `~/.local/bin`. Dieses Verzeichnis muss im
`PATH` liegen. So gebaute Binaries enthalten keine Update-Adresse und prüfen
nur auf Updates, wenn `SSHA_UPDATE_URL` gesetzt ist.

## Verbindungsablauf ändern

Das sichtbare Verhalten beschreibt
[Connection lifecycle](website/connection.md). Bei Änderungen an
[session.go](../internal/ssha/session.go) müssen diese Eigenschaften erhalten
bleiben:

- **Upload über stdin mit `-T`:** `RequestTTY force` in `~/.ssh/config` würde
  die Alias-Daten sonst durch ein Pseudo-Terminal leiten und verändern.
- **Exklusives Anlegen und Größenprüfung:** Die Session-Datei wird mit
  `set -C` neu angelegt. Remote-Startdateien, die von stdin lesen, können
  Alias-Daten verbrauchen; das fällt nur durch den Größenvergleich auf. Bei
  Fehler oder Signal wird die angefangene Datei entfernt.
- **Selbstlöschung statt Sperre:** Bash liest eine `--rcfile` vollständig ein,
  bevor sie Befehle daraus ausführt. Deshalb darf die erste Zeile die Datei
  löschen, und die Altersbereinigung trifft nur Reste abgebrochener
  Verbindungen. Der Remote-Trap räumt auf, falls Bash die Datei nicht gelesen
  hat, und erhält den Exit-Status.
- **Altersbereinigung nur best effort:** Sie warnt bei Fehlern, bricht aber
  nicht ab. Alle anderen Vorbereitungsschritte müssen gelingen. Nach einem
  Fehler wird keine weitere SSH-Verbindung aufgebaut.
- **`LogLevel=ERROR` statt `ssh -q`:** Fehler der Vorbereitung bleiben
  sichtbar. Die Hauptverbindung behält die normale SSH-Ausgabe.
- **Statuszeilen ohne Animation oder Cursor-Steuerung:** Passwort- und
  Host-Key-Rückfragen, Banner und Fehler von OpenSSH bleiben so bedienbar.
- **Keine eigenen Multiplexing-Optionen:** SSH-Optionen gehören in
  `~/.ssh/config`; `ssha doctor <host>` wertet sie nur aus.
- **Signale:** HUP, INT und TERM gehen an den laufenden OpenSSH-Prozess. Endet
  er nicht, wird er nach zwei Sekunden beendet.

## Build- und Release-Ablauf

### Endnutzer-Dokumentation lokal bearbeiten

Die öffentlichen englischen VitePress-Quellen liegen ausschließlich unter
`docs/website/`. Alle anderen Dokumente unter `docs/` sind Repository-Dokumentation
und werden nicht von VitePress veröffentlicht. Der Name `website` unterscheidet
die Markdown-Quellen vom VitePress-Verzeichnis `public` für statische Assets.
`docs/website/` ist die einzige gepflegte Nutzerdoku.
Entwicklungsdoku, Ideen und Pläne bleiben außerhalb dieses Quellverzeichnisses.
Eine explizite Seitenliste und Artefaktprüfung verhindern deren Veröffentlichung.

Mit Go aus `.tool-versions` und Bun 1.4.4:

```sh
bun install --frozen-lockfile
bun run docs:test
bun run docs:check
bun run docs:preview
```

`docs:check` umfasst Typecheck, statischen Build und Prüfung aller internen
Links einschließlich Fragmenten. `docs:dev` startet die Vorschau mit
Hot Reload; `docs:build` erstellt den geprüften statischen Output.
Fehlt die private Eingabe `build/docs-release.json`, erzeugt ein lokaler
Aufruf automatisch deutlich markierte Beispieldaten über Go.
Mit `bun run docs:prepare` lassen sie sich erneut erzeugen.
Die Beispiel-Downloads unter `example.invalid` existieren nicht.
In CI sind solche Defaults ausdrücklich verboten.

Die Installationsseite verwendet eine VitePress-`code-group` für manuelle
amd64-/arm64-Installation und den automatisch erkennenden Installer. Der
Vertrauenshinweis bleibt außerhalb der Reiter sichtbar. Ein natives
Details-Element bietet dieselben Befehle auch ohne JavaScript; beide Ansichten
werden aus denselben Go-Befehlsgeneratoren erzeugt.

VitePress wird über `vitepress@next` installiert; `bun.lock` fixiert derzeit
`2.0.0-alpha.21` und alle transitiven Abhängigkeiten. Updates des Lockfiles
erfolgen bewusst, nicht bei jedem Release. Bun führt VitePress direkt aus;
Node.js ist für die geprüfte Build-Konfiguration nicht nötig.
In CI installiert `oven-sh/setup-bun` Bun in der Version aus `.tool-versions`.

### Gemeinsame Veröffentlichung

[scripts/release.sh](../scripts/release.sh) baut statische Linux-amd64-/arm64-Binaries,
bindet die Tag-Version über `-ldflags` ein und erstellt Archive samt
SHA-256-Prüfsummen in `dist/`. Die Archive sind reproduzierbar: Derselbe
Commit ergibt mit derselben Go-Version bitgleiche Archive und Prüfsummen
(siehe [Release nachbauen](#release-nachbauen)).

Gepushte Tags `v*` starten den Workflow [Release](../.github/workflows/release.yml):

1. `check` führt die komplette CI als wiederverwendbaren Workflow aus.
2. `build` akzeptiert nur Tags der Form `vMAJOR.MINOR.PATCH[-prerelease]`,
   verlangt die Repository-Variable `SSHA_UPDATE_URL`, baut mit
   `release.sh` und legt `dist/` als Workflow-Artefakt ab.
3. `release` prüft die Archive gegen ihre SHA-256-Datei und erstellt mit
   `gh release create --verify-tag` das GitHub-Release zum vorhandenen Tag mit
   beiden Archiven und der Prüfsummendatei als Assets. Tags mit `-` werden als
   Prerelease markiert. Die Release-Assets sind unabhängig von der
   Aufbewahrungsdauer der Workflow-Artefakte.
4. Nur für stabile Tags folgen `docs-input`, `docs-build` und `pages`.

Nach einem stabilen Release veröffentlicht der Job `pages` auf GitHub Pages
eine responsive Download-Seite, `version.json` (weiterhin nur
Versionsnummer und Release-Link) sowie `install.sh`, die beiden
Linux-Archive und die SHA-256-Datei unter `downloads/` (nur Archive und
Prüfsummen). Die englische Endnutzer-Doku wird parallel unter `docs/`
veröffentlicht; die Startseite verlinkt sie. Es werden nur die Dateien des
neuesten stabilen Releases veröffentlicht, keine Entwicklungsbuilds.

Der Job ermittelt über die GitHub Releases API mit dem `GITHUB_TOKEN` des
Laufs die numerisch höchste stabile Version über alle Ergebnisseiten.
Entwürfe, Prereleases, Tags mit Prerelease-Suffix und Releases mit
Veröffentlichungsdatum in der Zukunft werden ignoriert. Folgeseiten aus dem
`Link`-Header müssen auf demselben API-Host liegen. Der Release-Link in
`version.json` stammt aus `html_url` und wird nur akzeptiert, wenn er genau
auf die Release-Seite dieses Tags in diesem Repository zeigt. Anschließend
lädt der Job die Assets ohne Token über
`https://github.com/<owner>/<repo>/releases/download/<tag>/`. Weiterleitungen
zum Asset-Speicher von GitHub folgt er nur über HTTPS. Vor der
Veröffentlichung prüft er beide Archive gegen deren SHA-256-Datei.
Fehlende Dateien, Download-Fehler oder abweichende Prüfsummen brechen die
Veröffentlichung ab; es gibt keine Download-Buttons zu ungeprüften oder
fehlenden Dateien. Das Token wird nur für API-Anfragen benutzt, nie an
Weiterleitungen gegeben und weder in der Seite noch in Download-Dateien
gespeichert.

Auch ein erneut ausgeführter Lauf eines älteren Tags darf weder Downloads
noch Dokumentation zurücksetzen. Er bricht deshalb bei einem anderen
höchsten stabilen Release ausdrücklich ab. Prerelease-Tags erzeugen ein als
Prerelease markiertes GitHub-Release, verändern die Pages-Veröffentlichung
aber nicht.

Nach `release` erzeugt `docs-input` die private Release-Eingabe aus
derselben höchsten stabilen Version. Die Doku muss aus deren Tag-Commit
stammen (`GITHUB_REF_TYPE=tag`, `GITHUB_REF_NAME`, `GITHUB_SHA`).
`docs-build` installiert mit `bun install --frozen-lockfile`, prüft die
Dokumentation und übergibt ausschließlich den statischen Output und
`build/docs.json` mit Tag, Commit, Pages-Basis und Datei-Prüfsummen. Beide
Jobs laufen nur für stabile Releases, nie für Branch-Pushes, Pull Requests
oder Prereleases.

Der finale `pages`-Job prüft zuerst, ob `SSHA_UPDATE_URL` genau auf
`version.json` unter der von `actions/configure-pages` gemeldeten
Pages-Adresse zeigt. Danach kontrolliert er Herkunft und Prüfsummen der Doku,
erzeugt ein frisches Staging-Verzeichnis für die vollständige Website und
kopiert die Doku nur nach `public/docs/`. Erst nach erfolgreicher Download-
und Inhaltsprüfung wird dieses Verzeichnis nach `public/` umbenannt.
Die höchste stabile Version wird unmittelbar vor Fertigstellung nochmals
abgefragt. Erst dann laden `actions/upload-pages-artifact` und
`actions/deploy-pages` die Seite im selben Job hoch. Das Artefakt heißt
`github-pages-<Versuch>`, damit ein wiederholter Lauf kein zweites Artefakt
gleichen Namens erzeugt. Vor dem Deploy wartet ein Schritt, bis es in der
Artefaktliste des Laufs erscheint; direkt nach dem Upload ist es dort
mitunter noch nicht sichtbar. Fehler verhindern die
Veröffentlichung; alte Artefakte, Beispieldaten, Caches und private Eingaben
werden nicht veröffentlicht. `version.json` bleibt unverändert bei
`version` und `release_url`.

Vorbereitung und Deployment liegen absichtlich in einem Job mit der
Concurrency-Gruppe `pages` (`cancel-in-progress: false`), die auch der
Bootstrap nutzt. So kann kein älterer Lauf zwischen Vorbereitung und
Deployment eines neueren veröffentlichen. GitHub hält pro Gruppe höchstens
einen wartenden Lauf und ersetzt ihn durch einen neueren. Das ist gewollt,
da ohnehin nur das höchste stabile Release veröffentlicht werden darf.

Die Download-Seite benötigt keine externen Schriftarten, Skripte oder
CSS-Dienste. Download-Links und Befehle sind auch ohne JavaScript nutzbar;
Architektur-Auswahl und Kopierknopf sind eine optionale Browser-Erweiterung.
Der Design-Schalter bietet **System**, **Hell** und **Dunkel**. Standardmäßig
folgt die Seite dem Systemfarbschema und reagiert auch auf dessen Änderungen.
Eine manuelle Auswahl bleibt lokal im Browser gespeichert; **System** entfernt
diese Vorgabe wieder. Ohne JavaScript folgt die Seite ebenfalls dem System.
Ist Browser-Speicher gesperrt, funktioniert der Schalter für die aktuelle
Seite weiter und zeigt beim Speichern einen Hinweis.
Die kopierbare Anleitung enthält HTTPS-Download-Befehle mit `curl` für das
ausgewählte Archiv und die Prüfsummendatei. Sie verwendet die Pages-Adresse
aus `SSHA_UPDATE_URL` (beim Bootstrap alternativ `SSHA_PAGES_URL` aus
`actions/configure-pages`), prüft danach die Dateien und installiert nach
`~/.local/bin`. Schlägt ein Download oder die Prüfung fehl, wird nicht
weiterinstalliert. Die Befehle setzen `curl` voraus und werden in einem
eigenen Download-Verzeichnis ausgeführt, ohne `sudo` oder `curl | sh`. PATH
und freiwillige Bash-/Zsh-Integration werden separat erklärt.
Zusätzlich wird `install.sh` für genau dasselbe Release erzeugt und auf der
Seite mit einem optionalen Einzeiler samt eigenem Kopierknopf angeboten.
Der Einzeiler führt das Skript direkt über eine Pipe aus; die Installation
startet erst mit dem Funktionsaufruf am Skriptende. Ein sichtbarer Hinweis
erklärt die Vertrauensanforderung. Ohne stabiles
Release wird weder ein Installer veröffentlicht noch ein Einzeiler angezeigt.

## Veröffentlichung wiederholen

Es gibt keinen Pages-Deploy von Branch-Pushes: Ein reiner
Download-Seiten-Deploy würde die parallel veröffentlichte Doku entfernen.
Korrekturen an Website, Installer oder Doku erscheinen mit dem nächsten
stabilen Release.

Zum erneuten Bereitstellen des bereits veröffentlichten höchsten stabilen
Releases unter **Actions > Release** dessen Lauf öffnen und den Job
`docs-input` über **Re-run this job** wiederholen. GitHub führt dabei auch
die abhängigen Jobs `docs-build` und `pages` erneut aus; das ist auch nach
abgelaufenen Artefakten (7 Tage) der richtige Weg. Ist nur `pages`
fehlgeschlagen und sind die Artefakte noch vorhanden, genügt **Re-run failed
jobs**. Nicht **Re-run all jobs** verwenden: `release` schlägt fehl, weil das
Release bereits existiert. Ein Lauf eines älteren Tags ist kein Ersatz.

## Einmalige Einrichtung auf GitHub

1. Das Repository muss öffentlich sein. Pages aus privaten Repositories
   erfordert einen kostenpflichtigen Plan, und Release-Assets privater
   Repositories lassen sich ohne Anmeldung nicht laden.
2. **Settings > Pages > Build and deployment > Source:** **GitHub Actions**.
3. **Settings > Environments > github-pages > Deployment branches and tags:**
   zusätzlich zu `main` die Tag-Regel `v*` erlauben. Die Umgebung lässt
   sonst nur Deployments vom Default-Branch zu, und der `pages`-Job eines
   Release-Tags wird abgewiesen.
4. **Settings > Secrets and variables > Actions > Variables:** die
   Repository-Variable
   `SSHA_UPDATE_URL=https://borstihd.github.io/ssh-aliases/version.json`
   anlegen. Die Variable ist öffentlich und kein Geheimnis. Release-Builds
   brechen bei fehlender oder leerer Variable ausdrücklich ab; der Job
   `build` gibt den effektiven Wert als `SSHA_UPDATE_URL=...` vor dem Build
   im Log aus. Das Release-Skript akzeptiert nur `https://`-URLs aus
   ASCII-Buchstaben, Ziffern und `.`, `_`, `~`, `%`, `/`, `-`, optional mit
   Port und einer Query aus denselben Zeichen plus `=`. Benutzerangaben,
   Fragmente und Shell-Metazeichen wie `$`, `(`, `;`, `&` oder
   Anführungszeichen werden abgelehnt. `ssha-pages` wendet dieselbe Regel auf
   `SSHA_UPDATE_URL` bzw. `SSHA_PAGES_URL` an, weil die Adresse in die
   kopierbaren Shell-Befehle und `install.sh` eingebettet wird. Die URL muss
   auf `/version.json` zeigen, nicht auf die Download-Startseite; der
   `pages`-Job prüft das gegen die tatsächliche Pages-Adresse. Die Adresse
   dauerhaft beibehalten, sonst erfahren installierte Clients nichts von
   neuen Releases.
5. **Settings > Actions > General > Workflow permissions:** **Read
   repository contents and packages permissions** als Standard; Jobs fordern
   weitere Rechte selbst an. Actions dürfen keine Pull Requests erstellen
   oder genehmigen.
6. **Settings > Advanced Security:** Secret Scanning mit Push Protection,
   Dependabot Alerts und Security Updates sowie **Private vulnerability
   reporting** aktivieren (siehe [SECURITY.md](../SECURITY.md)). Dependabot
   Version Updates konfiguriert [.github/dependabot.yml](../.github/dependabot.yml).
   CodeQL (Default Setup) ist optional.
7. **Settings > General > Releases:** **Enable release immutability**
   empfohlen. `gh release create` lädt die Assets in einen Entwurf hoch und
   veröffentlicht erst danach; Tag und Assets sind dann nicht mehr
   veränderbar.
8. **Settings > Rules > Rulesets:** ein Branch-Ruleset für `main`
   (Statusprüfungen **Go checks** und **Documentation scripts** erforderlich,
   kein Force-Push, kein Löschen) und ein Tag-Ruleset für `refs/tags/v*`
   (kein Aktualisieren und Löschen, Erstellen nur durch Maintainer).
9. Unter **Actions > Release > Run workflow** den Workflow auf `main`
   starten. Der Job `bootstrap` veröffentlicht eine Startseite ohne
   Downloads. Anschließend `https://borstihd.github.io/ssh-aliases/` ohne
   Anmeldung aufrufen.
10. Einen stabilen Tag wie unten beschrieben veröffentlichen. Danach die
    Manifest-URL prüfen, zum Beispiel mit
    `curl --fail --location https://borstihd.github.io/ssh-aliases/version.json`.
    Die Antwort muss JSON mit `version` und `release_url` sein.

Der Bootstrap läuft nur bei manuellem Start auf `main`. Auch er ermittelt
vor jeder Veröffentlichung die höchste stabile Release-Version: Gibt es
bereits ein Release, bricht er mit Verweis auf dessen vollständigen
Release-Lauf ab. Er darf die Dokumentation nicht durch eine reine
Download-Seite ersetzen. API-Fehler brechen den Job ab und werden nicht als
fehlendes Release behandelt.

Ohne stabiles Release veröffentlicht der Bootstrap eine Startseite mit
Release-Status, aber ohne Download-Buttons oder Installationsbefehle;
`version.json` und die Release-Doku existieren dann absichtlich noch nicht.
Es wird keine fiktive Versionsnummer veröffentlicht. Die Datei folgt mit dem
ersten stabilen Release.

Bis zur ersten erfolgreichen stabilen Pages-Veröffentlichung kann ein
Release-Binary bereits installiert werden; seine Update-Prüfung warnt dann
gegebenenfalls noch über einen nicht erreichbaren Endpunkt. Der Workflow
setzt keinerlei Token in die öffentlichen Pages-Dateien oder ins Binary ein.

## Veröffentlichung eines Tags

Den Tag manuell auf dem gewünschten, bereits gepushten Commit von `main`
erstellen und pushen, zum Beispiel:

```sh
git tag v0.7.0
git push origin v0.7.0
```

Die Workflow-Dateien müssen in diesem Commit enthalten sein. Kein Release in
der GitHub-Oberfläche anlegen und keine Release Notes vorab eintragen: Den
Release erstellt der Workflow. Ein bereits vorhandenes Release zum selben Tag
lässt den Job `release` fehlschlagen. Der Workflow verwendet nur das
automatisch bereitgestellte `GITHUB_TOKEN`; ein persönliches Zugangstoken ist
nicht erforderlich. Veröffentlichte Releases und ihre Assets nicht löschen,
damit Download-Links und `release_url` gültig bleiben.

Lokal installierte Entwicklungsbuilds melden
ohne eingebundenen Tag die Go-Modulversion aus den Buildinformationen, sofern
vorhanden (gegebenenfalls samt Dirty-Markierung), andernfalls `dev`.
Versionierte Release-Builds melden den eingebundenen Tag. Das Skript erstellt
keinen Tag und veröffentlicht bei lokalem Aufruf nichts; die Veröffentlichung
übernimmt ausschließlich der Release-Workflow.

## Release nachbauen

`release.sh` erzeugt deterministische Archive:

- Zeitstempel im Archiv sind der Commit-Zeitpunkt (`git log -1 --format=%ct`)
  bzw. ein vorgegebenes `SOURCE_DATE_EPOCH`. Ohne Git-Checkout und ohne
  `SOURCE_DATE_EPOCH` bricht das Skript ab.
- Eigentümer und Gruppe sind `0/0` ohne Namen, die Modi `0755` für `ssha`
  und `0644` für `README.md`, unabhängig von umask und Checkout.
- `gzip -n` speichert weder Dateiname noch Zeit.
- `GOAMD64=v1`, `GOARM64=v8.0` und ein leeres `GOFLAGS` sind fest gesetzt,
  damit die eigene Umgebung den Maschinencode nicht verändert.

So lässt sich ein veröffentlichtes Release unabhängig prüfen:

```sh
git clone https://github.com/borsTiHD/ssh-aliases.git ssha-rebuild && cd ssha-rebuild
git checkout vX.Y.Z
go version    # muss der Go-Version des Release-Builds entsprechen (.tool-versions)
SSHA_UPDATE_URL='https://borstihd.github.io/ssh-aliases/version.json' bash scripts/release.sh vX.Y.Z
curl -fLO https://github.com/borsTiHD/ssh-aliases/releases/download/vX.Y.Z/ssha_vX.Y.Z_SHA256SUMS
diff dist/ssha_vX.Y.Z_SHA256SUMS ssha_vX.Y.Z_SHA256SUMS
```

Voraussetzungen für einen bitgleichen Nachbau:

- **Dieselbe Go-Version** wie in CI (`golang` in `.tool-versions`, das
  `actions/setup-go` liest). Andere Go-Versionen erzeugen andere Binaries.
- **Dieselbe `SSHA_UPDATE_URL`**, weil sie in das Binary eingebettet wird.
  Der Wert steht im Log des Jobs `build`.
- **Ein sauberer Checkout des Tags.** Go bettet Commit und Änderungsstatus
  ein (`vcs.revision`, `vcs.modified`); lokale Änderungen ergeben ein anderes
  Binary.
- **GNU tar und gzip.** Mit GNU tar 1.35 und gzip 1.12 bzw. 1.13 entstehen
  identische Archive. Der Runner `ubuntu-latest` bringt die Versionen seines
  Runner-Images mit.

`TestReleaseArchivesAreReproducible` in `cmd/ssha-pages` sichert das
Archivformat ab, ohne zu kompilieren.

## Gepinnte Actions

Alle Actions in [.github/workflows/](../.github/workflows/) sind per
vollständigem Commit-SHA gepinnt, mit der Release-Version als Kommentar,
etwa `actions/checkout@<sha> # v7.0.1`. Versionstags von Actions lassen sich
verschieben, ein Commit-SHA nicht. Go und Bun kommen über
`go-version-file: .tool-versions` bzw. `bun-version-file: .tool-versions`
aus [.tool-versions](../.tool-versions). Release-Jobs verwenden keine Caches.
`TestWorkflowActionsArePinned` in `cmd/ssha-pages` erzwingt die Pins, die
einheitliche Version je Action sowie vollständige Versionen in
`.tool-versions`. Bun muss zusätzlich zu `packageManager` in `package.json`
passen. `TestWorkflowsAvoidExpressionInjection` verbietet `${{ … }}` in
`run`-Blöcken; Werte wie der Tag-Name gelangen nur über `env` in Skripte.

| Action | Jobs |
|---|---|
| `actions/checkout` | alle außer `release` |
| `actions/setup-go` | `go`, `build`, `docs-input`, `pages`, `bootstrap` |
| `oven-sh/setup-bun` | `docs`, `docs-build` |
| `actions/upload-artifact`, `actions/download-artifact` | `build`, `release`, `docs-input`, `docs-build`, `pages` |
| `actions/configure-pages`, `actions/upload-pages-artifact`, `actions/deploy-pages` | `pages`, `bootstrap` |

Dependabot schlägt wöchentlich neue Action-Versionen vor und aktualisiert
SHA und Kommentar gemeinsam. Vor dem Merge die Release Notes der Action
prüfen. Für ein Go- oder Bun-Update `.tool-versions` (bei Bun auch
`packageManager` in `package.json`) anpassen. Der Runner `ubuntu-latest`
und das vorinstallierte `gh` werden von GitHub aktualisiert und sind nicht
gepinnt.

Nach Änderungen an den Workflows lässt sich der Release-Pfad mit einem
Prerelease-Tag wie `v0.7.1-rc.1` testen. Er erzeugt ein als Prerelease
markiertes GitHub-Release und ändert die Pages-Veröffentlichung nicht.

## Vor einer produktiven Freigabe

**Ausstehende manuelle SSH-Abnahme:** Ohne freigegebenen Testhost sind reale
Anmeldung mit Agent/SSH-Konfiguration, Terminal/Prompt, interaktive Eingabe,
Ctrl-C, Remote-Bashrc/Overrides, normales `exit`, Abbruch-Cleanup und
serverabhängige Banner/MOTD-Ausgabe nicht abschließend geprüft.
Diese Punkte müssen vor einer produktiven Freigabe auf einem autorisierten
Testhost kontrolliert werden. Native arm64-Ausführung ist zusätzlich zum
Cross-Build auf entsprechender Hardware zu prüfen.