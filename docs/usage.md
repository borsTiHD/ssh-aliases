# Verwendung und Alias-Dateien

## Befehle

```sh
ssha server-a
ssha root@server-a
ssha list
ssha list server-a
ssha list root@server-a
ssha list --json
ssha list --json server-a
ssha hosts
ssha hosts --plain
ssha hosts --json
ssha doctor
ssha doctor server-a
ssha doctor --connect server-a
ssha init zsh
ssha init bash
ssha completion bash
ssha completion zsh
ssha --check-updates
ssha --help
ssha -h
ssha --version
ssha -v
```

Ein Ziel startet eine Session. Ohne Argument folgt eine Verwendungsmeldung
auf stderr mit Status 1. `list`, `hosts`, `doctor`, `init` und `completion` sind
reserviert; gleichnamige SSH-Ziele erreicht man mit `ssha -- list`,
`ssha -- hosts`, `ssha -- doctor`, `ssha -- init` beziehungsweise `ssha -- completion`.
Es gibt keine Weitergabe beliebiger SSH-Optionen. Port, Benutzer,
IdentityFile, ProxyJump usw. gehören in `~/.ssh/config`, damit Vorbereitung,
Upload und Hauptverbindung dieselben Einstellungen verwenden.

Ziele haben die Form `[user@]host`. Hosts erlauben ASCII-Buchstaben, Ziffern,
Punkt, Unterstrich und Bindestrich; Benutzer zusätzlich `+`. Leere Namen,
führende Bindestriche, `.`, `..`, Pfade, Leerzeichen, URI-/Port-Syntax und
IPv6-Literale werden abgelehnt. Für IPv6 oder abweichende Benutzernamen einen
SSH-Host-Alias mit `HostName` bzw. `User` in der SSH-Konfiguration verwenden.

## SSH-Hostliste

`ssha hosts` zeigt eine sortierte Tabelle mit den Spalten `HOST` und `SOURCE`.
Grundlage sind die konkreten Namen aus `Host`-Direktiven in `~/.ssh/config`
und deren eingebundenen Dateien. Zum Beispiel erfasst
`Include ~/.ssh/*.config` automatisch neue passende Dateien beim nächsten
Aufruf. Nicht eingebundene Dateien werden nicht durchsucht.

`Include` wird rekursiv verarbeitet. Mehrere Pfade pro Direktive, Globs,
absolute Pfade, `~/`, Anführungszeichen und maskierte Leerzeichen werden
unterstützt. Relative Include-Pfade beziehen sich wie bei der persönlichen
OpenSSH-Konfiguration auf `~/.ssh`, nicht auf das Verzeichnis der gerade
gelesenen Datei. Globs erfassen versteckte Pfadbestandteile nur, wenn der
jeweilige Bestandteil des Musters ausdrücklich mit einem Punkt beginnt.
Schlüsselwörter sind unabhängig von der Groß-/Kleinschreibung;
`Host=server-a` ist ebenfalls möglich.

Aus `Host server-a server-b` entstehen zwei Einträge. Muster wie `Host *`,
`Host web-?` und negierte Namen werden ausgelassen, ebenso Namen außerhalb
der oben beschriebenen Zielsyntax. Konkrete Namen auf derselben Zeile bleiben
erhalten. `HostName`, `ProxyJump` und Weiterleitungen erzeugen keine weiteren
Einträge. Namen werden unverändert, einschließlich Groß-/Kleinschreibung,
lexikografisch sortiert und dedupliziert.

Die Quelle nennt Dateipfad und 1-basierte Zeile. Mehrfach definierte Namen
führen alle eindeutigen Fundstellen auf, nach Pfad und Zeile sortiert.
Pfade innerhalb des Home-Verzeichnisses sind relativ dazu, andere absolut.
Symlinks auf reguläre Dateien sind erlaubt; die Anzeige behält den
eingebundenen Pfad bei. Nicht druckbare Zeichen in Tabellenpfaden werden
maskiert.

- `ssha hosts --plain`: nur Namen, einer pro Zeile, ohne Überschrift.
- `ssha hosts --json`: Objekt mit `schema_version: 1` und `hosts`;
	jeder Host enthält `name` und `sources`, jede Quelle `path` und `line`.

Die Ausgabeoptionen sind gegenseitig exklusiv. Ohne Treffer ist die Plain-
Ausgabe leer, JSON enthält `hosts: []`, die Tabelle nur ihre Überschrift.
Fehlende Konfigurationsdateien und Includes ohne Treffer sind erlaubt.
Lesefehler, nicht reguläre Dateien, fehlerhafte relevante Direktiven,
Include-Zyklen oder Ressourcenüberschreitungen brechen mit Fehlerstatus ab,
ohne eine unvollständige Liste auszugeben. Grenzen sind 32 Include-Ebenen,
1024 Datei-Lesevorgänge, insgesamt 16 MiB Inhalt und 1 MiB pro Zeile.
Include-Pfadexpansionen mit `${VAR}`, `%` oder `~andererBenutzer` werden
ausdrücklich als nicht unterstützt gemeldet.

Dies ist eine **statische Übersicht deklarierter Namen**, keine Auswertung
der effektiven Verbindungseinstellungen oder Erreichbarkeitsprüfung.
Includes innerhalb von `Host`- oder `Match`-Blöcken werden unabhängig von
deren Bedingungen durchsucht. Insbesondere wird `Match exec` niemals
ausgeführt. Es werden weder SSH noch DNS-Abfragen oder Update-Prüfungen
gestartet. Systemkonfiguration, `known_hosts` und ausschließlich aus
Alias-Hostdateien (`ssha/remote/hosts/`) bekannte Namen gehören nicht zur
Hostliste.

## Diagnose

`ssha doctor` prüft lokal, ob `ssh` im `PATH` verfügbar ist. Mit einem
Ziel werden zusätzlich die ausgewählten Remote-Aliasdateien in ihrer
Ladereihenfolge geprüft. Fehlende optionale Dateien sind erlaubt; vorhandene
Dateien werden mit `bash -n` syntaktisch geprüft, aber niemals ausgeführt.
Fehlt `bash`, wird die Syntaxprüfung als Warnung übersprungen.
Alias-Dateien dürfen Symlinks auf reguläre Dateien sein, etwa aus einem
Dotfiles-Repository; `doctor` prüft dann das Ziel. Ein Symlink ins Leere wird
wie beim Verbindungsaufbau als fehlende Datei behandelt und als Warnung
gemeldet; ein Symlink auf etwas anderes als eine reguläre Datei ist ein
Fehler.
Mit und ohne Ziel warnt `doctor`, wenn unter `ssha/remote/hosts/` Dateien
liegen, deren Name kein gültiger Zielhost ist (siehe
[Alias-Übersicht](#alias-übersicht)). Solche Dateien werden nie geladen.
Mit einem Ziel prüft `doctor` außerdem alle passenden Musterdateien in
Ladereihenfolge; gültige Muster werden nicht als ungültige Hostnamen gemeldet.
Lässt sich dieses Verzeichnis nicht lesen, etwa weil das
Alias-Verzeichnis ungültig oder unzugänglich ist, warnt `doctor` ebenfalls;
mit Ziel schlägt dann zusätzlich die Prüfung der Alias-Dateien fehl.

Ohne `--connect` baut `doctor` keine Verbindung auf. Mit einem Ziel wertet er
die SSH-Konfiguration lokal mit `ssh -G` aus und meldet als Information, ob
Upload und Session sich per Multiplexing eine Anmeldung teilen (siehe
[Verbindung](connection.md#weniger-anmeldungen-mit-ssh-multiplexing)).
`ssh -G` verbindet sich nicht, führt aber `Match exec`-Befehle aus der
eigenen Konfiguration aus; lässt sich die Konfiguration nicht auswerten, ist
das ein Fehler. Informationen zählen weder als Warnung noch als Fehler.
`ssha doctor
--connect <host>` führt ausdrücklich einen nicht-interaktiven SSH-Test auf die
Erreichbarkeit und Remote-Bash aus. Dabei werden keine Aliasdateien übertragen
und keine interaktive Sitzung gestartet. Diagnoseberichte erscheinen auf
stderr; Warnungen ergeben Exitstatus 0, fehlgeschlagene Prüfungen einen
nicht-Null-Exitstatus.

## Alias-Dateien und Reihenfolge

Alias-Dateien liegen unter `$XDG_CONFIG_HOME/ssha/`. Ist `XDG_CONFIG_HOME`
nicht gesetzt, leer oder relativ, gilt `~/.config/ssha/`. Bei einem gültigen
`XDG_CONFIG_HOME` wird ausschließlich dessen Unterverzeichnis `ssha/`
verwendet, auch wenn es fehlt; einen Rückgriff auf `~/.config/ssha/` gibt es
dann nicht. CLI, `ssha init`-Hook und Completion wenden dieselbe Regel an;
ein eigenes `XDG_CONFIG_HOME` muss dafür exportiert sein. Im Folgenden steht
`ssha/` für dieses Verzeichnis.

| Datei | Optional lokal | Remote |
|---|---|---|
| `ssha/local` | zuerst | nie |
| `ssha/shared` | danach | nach Remote-Bashrc |
| `ssha/remote/common` | nie | danach |
| `ssha/remote/hosts/<muster>` | nie | nach `remote/common`, allgemein vor spezifisch |
| `ssha/remote/hosts/<host>` | nie | zuletzt |

Spätere Definitionen gewinnen. Musterdateien dürfen `*` (null oder mehr
Zeichen) und `?` (genau ein Zeichen) enthalten und werden gegen den ganzen
eingegebenen Zielhost ohne Benutzeranteil geprüft. Zum Beispiel gilt
`ssha/remote/hosts/web-*` für `web-1` und `web-2`; `web` ohne Wildcard bleibt
ein exakter Hostname. Zeichenklassen, Negation, Escape-Syntax und andere
Wildcard-Zeichen werden nicht unterstützt. Das Matching erfolgt intern und
führt keine Shell- oder Dateisystem-Glob-Expansion aus. Muster sollten eng
gefasst sein; `ssha/remote/common` gilt bereits für alle Ziele.

Treffen mehrere Muster zu, werden sie deterministisch von allgemeiner zu
spezifischer geladen: mehr Wildcard-Operatoren zuerst, dann weniger wörtliche
Zeichen, dann lexikografisch nach Mustername. Danach wird immer die exakte
Hostdatei geladen, die damit alle Muster überschreiben kann. Entscheidend ist
der eingegebene Zielname, nicht ein durch SSH aufgelöster Hostname. Auch ein
Ziel namens `common` lädt zuerst `ssha/remote/common` und danach passende
Muster und `ssha/remote/hosts/common`.

Beispiele mit dem Standardpfad:

```sh
# ~/.config/ssha/shared
alias ll='ls -la'
alias gs='git status'

# ~/.config/ssha/remote/common
alias logs='journalctl -f'

# ~/.config/ssha/remote/hosts/server-a
alias logs='docker logs -f app'
```

Die Remote-Startdatei lädt zuerst die vorhandene `~/.bashrc`. Fehlende
optionale Dateien und ein fehlendes Alias-Verzeichnis sind erlaubt; andere
Lesefehler brechen ab, etwa wenn `XDG_CONFIG_HOME` oder `ssha/` kein
zugängliches Verzeichnis ist. Auch ohne Alias-Dateien ist eine normale
interaktive Bash mit Remote-Bashrc möglich.
Quelldateien werden unverändert übertragen, mit sicheren Zeilenumbrüchen
an Dateigrenzen. `ssha/local` wird weder gelesen noch übertragen,
wenn eine Verbindung aufgebaut wird. Auf dem Zielserver wird kein
Alias-Verzeichnis angelegt. Alias-Dateien und das Verzeichnis `ssha/` selbst
dürfen Symlinks sein, etwa in ein Dotfiles-Repository.

**Alias-Dateien sind vertrauenswürdiger, ausführbarer Shell-Code.**
Das CLI führt sie lokal weder beim Listen noch beim Zusammenstellen aus.
Die Remote-Bash und der freiwillige lokale Hook führen sie dagegen aus.
Geteilte Dateien müssen sowohl zur lokalen Shell als auch zur Remote-Bash
passen; es erfolgt keine Syntaxübersetzung.

## Alias- und Funktionsübersicht

`ssha list` zeigt lokale, geteilte und gemeinsame Remote-Definitionen sowie
sortiert verfügbare exakte Host-Dateien und Musterdateien getrennt (auch über
Symlinks auf reguläre Dateien; Symlinks ins Leere werden ausgelassen). Exakte
Hostdateien verwenden gültige Zielnamen. Musterdateien verwenden dieselben
ASCII-Hostzeichen sowie `*` und `?`; ungültige Dateinamen können nicht
ausgewählt werden und erscheinen im Abschnitt „Ignored host files“ mit
maskierten Sonderzeichen. `ssha hosts` und die Shell-Completion führen
weiterhin nur konkrete Namen auf, niemals Muster. `ssha list <host>` zeigt die
tatsächlich ausgewählten Remote-Quellen. Einfache einzeilige Definitionen wie
`alias name='befehl'` sowie gängige Funktionsdeklarationen werden nach Quelle
getrennt als **Aliases** beziehungsweise **Functions** angezeigt. Für
Funktionen erscheinen Name und 1-basierte Deklarationszeile. Mehrfach erkannte
Namen werden getrennt je Kategorie mit ihrer Quellenreihenfolge aufgelistet
(auch innerhalb derselben Datei); ein Alias und eine Funktion gleichen Namens
gelten nicht als Override.
Die Gesamtübersicht unterscheidet dabei nicht zu einer einzigen Laufzeit
zusammengehörende lokale und Remote-Definitionen.

Dies ist kein Shell-Parser: mehrzeilige, dynamische, bedingte Definitionen,
mehrere Zuweisungen pro `alias`-Befehl und komplexe Alias-Namen werden nicht
zuverlässig analysiert. Für Funktionen werden `name() {`, `name () {`,
`function name {` und `function name() {` mit der bestehenden begrenzten
Namenssyntax aus `A-Z`, `a-z`, `0-9`, `_` und `-` erkannt. Die öffnende
Klammer darf in der Folgezeile stehen. Auch scheinbar einfache Zeilen
innerhalb einer Funktion, einer mehrzeiligen Zeichenkette oder eines
Here-Documents können als Definition erscheinen.
Die Analyse ändert niemals den übertragenen Inhalt.

## JSON-Ausgabe

`ssha list --json [host]` gibt eine versionierte JSON-Übersicht aus. `host`
ist der aufgelöste Hostname oder `null` für die Gesamtübersicht. Das Objekt
enthält `schema_version`, `sources`, `aliases`, `overrides`, `functions`,
`function_overrides`, `host_files`, `pattern_files` und
`ignored_host_files`.
Quellpfade sind relativ zum XDG-Konfigurationsverzeichnis und verwenden `/`,
zum Beispiel `ssha/shared` oder `ssha/remote/hosts/server-a`. Jede Quelle
nennt `context` (`local` oder `remote`), `path`, `exists` und ihre
1-basierte `load_position`. In der Gesamtübersicht werden lokale und entfernte
Quellen getrennt aufgeführt; geteilte Dateien können daher in beiden
Kontexten erscheinen. Der Kontext `local` enthält genau die Dateien, die der
`ssha init`-Hook lädt (`ssha/local`, dann `ssha/shared`), der Kontext
`remote` die Dateien der Remote-Startdatei. `host_files` enthält die Namen
vorhandener regulärer exakter Hostdateien und `pattern_files` die gültigen
Musterdateien (Symlinks werden aufgelöst), ohne deren Inhalte einzulesen.
`ignored_host_files` enthält die übrigen regulären Dateien, die wegen ihres
Namens nie geladen werden. Diese drei Listen sind nur in der Gesamtübersicht
gefüllt und sonst leer.

`aliases` enthält pro erkannter einfacher Definition Name, Kontext sowie
Quellpfad und 1-basierte Zeile. `overrides` gruppiert wiederholte Namen nur
innerhalb desselben Kontexts und nennt alle Definitionen sowie den Gewinner
gemäß Ladefolge. `functions` verwendet dieselbe Struktur, während
`function_overrides` ausschließlich wiederholte Funktionsnamen gruppiert.
Alias- und Funktionsdefinitionen bleiben dabei getrennt.
Wie die Textausgabe ist dies kein vollständiger Shell-Parser. Ungültiges UTF-8
in Dateinamen wird beim JSON-Encoding durch das Unicode-Ersatzzeichen U+FFFD
ersetzt.
Bei Lesefehlern bleibt stdout leer; die Fehlermeldung erscheint auf stderr.

Die Shell-Completion wird mit `ssha completion bash` oder
`ssha completion zsh` ausgegeben. Sie schlägt Unterbefehle, Optionen und
die Vereinigungsmenge aus SSH-Konfigurationshosts und regulären
Alias-Hostdateien aus `ssha/remote/hosts/` mit gültigen Zielnamen vor, auch nach einem
Benutzerteil wie `root@`. Pro Vervollständigung wird `ssha hosts --plain`
einmal aufgerufen; Änderungen an Includes und Hostnamen erscheinen deshalb
ohne Cache oder Shell-Neustart. Bei Fehlern oder fehlendem `ssha` bleiben
die bisherigen Aliasdatei-Kandidaten verfügbar, ohne Fehlermeldung im Prompt.
In Bash funktioniert das unabhängig davon, ob
`COMP_WORDBREAKS` das Zeichen `@` enthält. Aliasdateien werden nicht
gesourced; SSH wird nicht gestartet. Die manuelle Einrichtung steht
unter [Installation und Shell-Integration](installation.md).