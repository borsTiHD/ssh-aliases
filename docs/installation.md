# Installation und Shell-Integration

## Voraussetzungen

- Lokal: Linux (einschliesslich WSL), `ssh` aus OpenSSH.
- Zum Bauen: Go 1.27.2 oder neuer (siehe [go.mod](../go.mod) und
  [.tool-versions](../.tool-versions)); keine externen Go-Abhängigkeiten.
- Remote: Bash, eine POSIX-kompatible SSH-Kommandoshell, `cat`, `wc`,
  `mkdir`, `chmod`, `find` (mit `-maxdepth`, `-uid`, `-mtime` und `-exec ... +`),
  `id`, `rm` und `rmdir`. SCP oder SFTP werden nicht benötigt.
  Die Tests verwenden GNU-Werkzeuge.
- Zsh oder Bash nur für die **optionale lokale** Shell-Integration.

macOS und natives Windows sind in Version 1 nicht unterstützt.

## Installation aus dem Checkout

```sh
go install ./cmd/ssha
```

Das Binary landet in `GOBIN`, falls gesetzt, sonst in `$(go env GOPATH)/bin`.
Dieses Verzeichnis muss bereits im `PATH` liegen oder manuell aufgenommen werden.
Es wird nicht automatisch nach `~/.local/bin` installiert.

Der echte Modulpfad ist
`github.com/borsTiHD/ssh-aliases`. Nach Bereitstellung eines
versionierten Tags ist auch
`go install github.com/borsTiHD/ssh-aliases/cmd/ssha@<version>`
möglich. Es wird hier kein bereits veröffentlichter Release vorausgesetzt.

## Installation eines Releases

Ein passendes Linux-Release-Archiv (amd64 oder arm64) samt Versions-Prüfsummendatei
von der öffentlichen [Download-Seite](https://borstihd.github.io/ssh-aliases/)
herunterladen. Dort stehen das neueste stabile Release und eine kopierbare
Installationsanleitung mit Architektur-Auswahl bereit. Die Dateien sind
zusätzlich als Assets des [GitHub-Release](https://github.com/borsTiHD/ssh-aliases/releases) verfügbar.
Die kopierbaren Download-Befehle verwenden für beide Dateien einen zur Laufzeit
erzeugten Zeitstempel als URL-Parameter und `Cache-Control: no-cache`, um
veraltete Cache-Antworten unmittelbar nach einem Release zu umgehen.
Das ersetzt keine abgeschlossene Pages-Veröffentlichung; die SHA-256-Prüfung
bleibt zwingend vor der Installation.

Optional bietet die Download-Seite zusätzlich einen kopierbaren Einzeiler für
`install.sh`. Er leitet das Skript mit `curl | sh` direkt zur lokalen Ausführung
weiter, ohne es als Datei zu speichern. Der Einzeiler benötigt Bash und curl;
Bash meldet durch `pipefail` auch Fehler beim Skript-Download. Das Skript erkennt
Linux amd64/arm64 automatisch, prüft die Archiv-Prüfsumme und installiert ohne
`sudo` nach `~/.local/bin/ssha`. Temporäre Dateien werden auch bei Fehlern
entfernt; Shell-Konfigurationen werden nicht verändert. Skript und Downloads
verwenden die oben beschriebene Cache-Umgehung.

**Dieser Weg führt heruntergeladenen Code aus und setzt Vertrauen in die
Download-Seite voraus.** Die Archiv-Prüfsumme authentifiziert nicht das Skript.
Wer vorher prüfen möchte, kann das verlinkte Skript lesen oder weiterhin die
ausführlichen, sichtbaren Installationsbefehle verwenden.

Nach dem Herunterladen:

```sh
# Im Download-Verzeichnis; VERSION auf den tatsächlichen Tag setzen.
VERSION=v0.1.0
sha256sum --ignore-missing -c "ssha_${VERSION}_SHA256SUMS"
tar -xzf "ssha_${VERSION}_linux_amd64.tar.gz" ssha
mkdir -p "$HOME/.local/bin"
install -m 0755 ssha "$HOME/.local/bin/ssha"
```

Bei diesem manuellen Installationsweg muss `~/.local/bin` im `PATH` liegen.
Weder `sudo` noch `curl | sh` sind erforderlich. Für Updates denselben
Installationsweg erneut mit dem gewünschten Stand verwenden. Zum Entfernen
nur das installierte Binary löschen und gegebenenfalls den freiwilligen
Shell-Hook entfernen. Alias-Dateien und SSH-Konfiguration bleiben unangetastet.

## Optionale lokale Integration und Migration

Für reine SSH-Verbindungen ist **kein** Eintrag in `.zshrc` oder `.bashrc`
erforderlich. Nur wer lokale Aliase laden möchte, ergänzt freiwillig:

```sh
# In ~/.zshrc
eval "$(ssha init zsh)"

# Oder in ~/.bashrc
eval "$(ssha init bash)"
```

Das Installationsverzeichnis muss **vor** dem `eval`-Aufruf im `PATH` stehen.
Bei Installation nach `~/.local/bin` daher
`export PATH="$HOME/.local/bin:$PATH"` davor setzen. Wird der Hook aus einer
separaten Datei wie `~/.zsh_config` geladen, muss die PATH-Erweiterung bereits
vor dem `source` dieser Datei erfolgen.

Der ausgegebene Hook lädt still zuerst `ssha/local`, dann `ssha/shared` aus
`$XDG_CONFIG_HOME/ssha/` beziehungsweise `~/.config/ssha/`, sofern vorhanden
(siehe [Alias-Dateien und Reihenfolge](usage.md#alias-dateien-und-reihenfolge)).
Ein eigenes `XDG_CONFIG_HOME` muss wie `PATH` vor dem `eval`-Aufruf
exportiert sein. Der Aufruf `ssha init bash|zsh` prüft standardmäßig nicht
auf Updates, damit der Shell-Start nicht verzögert wird; mit
`SSHA_INIT_UPDATE_CHECK=1` lässt sich das einschalten (siehe
[Update-Prüfung](updates.md)). Hinweise und Prüfungsfehler erscheinen
ausschließlich auf stderr, niemals im ausgegebenen Shell-Code. Der Hook selbst enthält keine CLI-Implementierung
und führt beim Erzeugen keinen Alias-Code aus. Das Tool bearbeitet keine
Konfiguration.

## Optionale Shell-Completion

Die Completion wird als Shell-Code ausgegeben und muss manuell installiert
werden. Mit Bash und `bash-completion`:

```sh
mkdir -p "$HOME/.local/share/bash-completion/completions"
ssha completion bash > "$HOME/.local/share/bash-completion/completions/ssha"
```

Mit Zsh eine Completion-Datei erzeugen:

```sh
mkdir -p "$HOME/.zfunc"
ssha completion zsh > "$HOME/.zfunc/_ssha"
```

`~/.zshrc` muss den benutzerdefinierten Completion-Pfad vor `compinit`
hinzufügen:

```sh
fpath=("$HOME/.zfunc" $fpath)
autoload -Uz compinit && compinit
```

Zum Aktualisieren den jeweiligen `ssha completion`-Befehl erneut ausführen
und die Shell neu starten. Das ist auch beim Wechsel von einer älteren
Completion auf die Hostlisten-Integration nötig. Danach werden Änderungen
an SSH-Hosts und Includes beim nächsten Tab-Druck berücksichtigt, ohne
erneute Installation der Completion oder Shell-Neustart.

Die Completion kombiniert Dateinamen aus `ssha/remote/hosts/` im
Alias-Verzeichnis mit der Ausgabe
von `ssha hosts --plain`. SSH-Konfigurationen werden nur statisch eingelesen;
Aliasdateien und `Match exec` werden niemals ausgeführt. SSH wird nicht
gestartet. Die Details stehen unter [SSH-Hostliste](usage.md#ssh-hostliste).
Shell-Konfigurationen werden vom CLI nicht automatisch bearbeitet.