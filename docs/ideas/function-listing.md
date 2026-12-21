# Funktionen in der Alias-Übersicht anzeigen

## Status

Geprüfter und umgesetzter Konzeptplan. `ssha list` zeigt neben den bisher
erkannten Alias-Definitionen nun auch die hier beschriebenen
Funktionsdeklarationen an. Das Dokument hält Umfang, Grenzen und
Abnahmekriterien der Umsetzung fest.

## Ausgangspunkt

Alias-Dateien enthalten ausführbaren Shell-Code und können neben Aliasen auch
Funktionen definieren, zum Beispiel:

```bash
project-action() {
  case "$1" in
    status|start|stop)
      printf 'Requested action: %s\n' "$1"
      ;;
    *)
      printf 'Usage: project-action {status|start|stop}\n' >&2
      return 2
      ;;
  esac
}
```

`ssha list <host>` zeigt derzeit nur einfache, einzeilige
`alias name=...`-Definitionen. Die Datei wird dabei nicht ausgeführt. Eine
Funktion aus einer ausgewählten Remote-Aliasdatei bleibt daher unsichtbar,
obwohl sie in der interaktiven Remote-Bash verfügbar ist.

## Ziel

`ssha list` soll neben Aliasen auch erkannte Funktionsnamen anzeigen und beide
Arten von Definitionen deutlich voneinander trennen. Die Funktion soll
weiterhin eine statische Übersicht der ausgewählten Quellen sein: keine
Shell-Ausführung, keine Verbindung und keine Behauptung, den effektiven
Laufzeitzustand vollständig zu kennen.

## Vorgeschlagener Umfang

- `ssha list <host>` erkennt Funktionsdeklarationen in allen für diesen Host
  ausgewählten Remote-Quellen: `ssha/shared`, `ssha/remote/common`, alle
  passenden Musterdateien und die exakte Hostdatei.
- Die Gesamtübersicht folgt den vorhandenen lokalen und Remote-Kontexten.
  Ohne ausgewählten Host liest sie deshalb nur `local`, `shared` und
  `remote/common`; sie liest weder exakte Hostdateien noch Musterdateien
  ein.
- Die Textausgabe gruppiert erkannte Namen je Quelle in klar getrennte
  Abschnitte **Aliases** und **Functions**. Innerhalb des Functions-Abschnitts
  werden Name und 1-basierte Deklarationszeile angezeigt; der vorhandene
  Quellenkopf nennt bereits den Quellpfad. Eine vorhandene Alias-Zeile bleibt
  inhaltlich unverändert.
- `ssha list --json [host]` erhält die Felder `functions` und
  `function_overrides`. Ein Funktionseintrag enthält `name`, `context` und
  `source` mit `path` und 1-basiertem `line`. Ein Funktions-Override enthält
  wie ein Alias-Override `name`, `context`, geordnete `definitions` und
  `winner`.
- `schema_version` bleibt `1`: Beide Felder sind additive Erweiterungen und
  alle vorhandenen Felder behalten Bedeutung und Form. Clients sollen wie
  bei erweiterbaren JSON-Schemata unbekannte Felder tolerieren. Ein Wechsel
  der Schema-Version würde bestehende Felder nicht kompatibler machen und
  wird einer späteren inkompatiblen Änderung vorbehalten.
- Wiederholte Funktionsnamen werden getrennt von Alias-Overrides behandelt.
  Ein Alias und eine Funktion gleichen Namens sind keine Definitionen
  derselben Kategorie und erzeugen keinen Override über Kategorien hinweg.
  Innerhalb jeder Kategorie gewinnt die letzte Definition gemäß Ladefolge
  desselben Kontexts.

## Erkennung und Grenzen

Eine vollständige Shell-Analyse ist nicht Ziel. Als erster Umfang werden
folgende gängige Bash-Deklarationsköpfe unterstützt:

- `name() {`
- `name () {`
- `function name {`
- `function name() {`

Leerzeichen und Tabulatoren sind vor oder zwischen den Bestandteilen erlaubt.
Die öffnende Klammer darf auf der nächsten relevanten Zeile stehen; dazwischen
dürfen Leerzeilen und Kommentarzeilen liegen. Der Scanner merkt sich dafür
nur einen ausstehenden Deklarationskopf. Er verfolgt keine Kontrollstrukturen
und wertet keinen Funktionskörper aus.

Funktionsnamen verwenden im ersten Umfang dieselbe begrenzte Zeichensyntax
wie die vorhandene statische Alias-Erkennung: `A-Z`, `a-z`, `0-9`, `_` und
`-`, mindestens ein Zeichen. Damit werden auch gängige Namen wie
`project-action` erkannt. Bash akzeptiert darüber hinaus ungewöhnlichere
Funktionsnamen sowie `Bash`-spezifische dynamische Formen; diese gehören
nicht zum zugesagten Umfang.

Die Ausgabe enthält nur den erkannten Namen und dessen Fundstelle, nicht den
Funktionskopf oder -körper.

Shell-Syntax ist dynamisch: Deklarationen können bedingt, zusammengesetzt,
indirekt oder über weitere Dateien geladen sein. Der erste Scanner wird
zeilenbasiert sein. Er überspringt vollständige Kommentarzeilen, kann aber
funktionsartige Zeilen in Here-Documents oder mehrzeiligen Zeichenketten
fälschlich erkennen und ungewöhnliche Schreibweisen übersehen. Er muss
belegen, dass Inline-Kommentare nach einem Deklarationskopf verarbeitet
werden können, darf den Kommentarinhalt aber nicht als Deklaration werten.

Eine angezeigte Funktion ist deshalb nicht zwingend in jeder Sitzung definiert;
eine nicht angezeigte Funktion kann zur Laufzeit dennoch verfügbar sein.
Ausgabe und Dokumentation müssen diese Einschränkung deutlich machen.

Die Liste ist keine Sicherheitsprüfung. Alias-Dateien bleiben
vertrauenswürdiger Shell-Code, der beim Laden ausgeführt wird. Das Auflisten
von Funktionsnamen darf diesen Code niemals ausführen.

## Getroffene Entscheidungen

- Nur die oben genannten Deklarationsformen und Namezeichen werden versprochen.
  Die Klammer darf auf die folgende relevante Zeile wechseln.
- Funktionsnamen verwenden dieselbe Zeichenklasse wie statisch erkannte
  Aliasnamen. Das ist bewusst enger als Bash, dafür deterministisch und
  unabhängig von einer lokal installierten Shell.
- Funktionsdefinitionen und Funktions-Overrides erhalten eigene JSON-Felder.
  Ihre Reihenfolge und Gewinner werden nur innerhalb eines `context`
  berechnet.
- Die JSON-Schema-Version bleibt bei `1`; der genaue Erweiterungstext wird
  in `docs/website/reference/json.md` dokumentiert.
- Es werden Name und Fundstelle ausgegeben, nicht Quelltext des Körpers oder
  des Deklarationskopfs.

## Umsetzungsskizze

1. Den internen Scan von `aliasSource` so erweitern, dass jede Datei getrennte
   Alias- und Funktionsdefinitionen enthält. Die Dateiinhalte werden weiterhin
   genau einmal gelesen; die bestehende Quelle, der Kontext und die
   Ladeposition bleiben unverändert.
2. Neben dem Alias-Regexp einen kleinen zeilenbasierten Funktionsscanner
   einführen. Er liefert nur `name` und die Zeile des Deklarationskopfs und
   erhält keinen Zugriff auf Ausführungsfunktionen oder Prozesse. Dafür ist
   keine zusätzliche Bibliothek erforderlich.
3. Die bestehende Override-Berechnung auf beide Definitionsarten anwenden,
   ohne Kategoriegrenzen zu überschreiten. Die bisherigen `overrides` bleiben
   ausschließlich Alias-Overrides.
4. Die Textausgabe pro Quelle um `Aliases`- und `Functions`-Abschnitte
   ergänzen. Die vorhandenen Textblöcke für Hostdateien bleiben unverändert.
   Nach dem bestehenden Alias-Override-Block folgt bei Bedarf ein separater
   Funktions-Override-Block.
5. Das JSON-Modell um leere, nicht `null` befüllte `functions`- und
   `function_overrides`-Arrays ergänzen. Auch auf Lesefehler darf weiterhin
   keine teilweise Ausgabe entstehen.
6. CLI-Dokumentation und VitePress-Referenz gemeinsam aktualisieren:
   `docs/usage.md`, `docs/website/aliases.md` und
   `docs/website/reference/json.md`.

## Umgesetzte Tests

- Positive Fälle für `name() {`, `name () {`, `function name {`,
  `function name() {`, Einrückung, Klammer in der Folgezeile sowie
  Leerzeilen/Kommentare dazwischen.
- Negative Fälle für vollständige Kommentare, funktionsartige Texte in
  einzeiligen Zeichenketten, ungültige oder nicht unterstützte Namen und
  unvollständige Deklarationsköpfe.
- Wiederholte Funktionsnamen über mehrere Quellen einschließlich passender
  Musterdateien; die letzte Quelle gewinnt pro Kontext.
- Gleicher Name als Alias und Funktion erzeugt zwei unabhängige Definitionen
  und keine Über-Kategorie-Overrides.
- Gesamtübersicht ohne eingelesene Hostdateien; host-spezifische Ausgabe mit
  den tatsächlich ausgewählten Quellen in bestehender Ladefolge.
- Ein Funktionskörper und andere Dateiinhalte erzeugen beim Listen keinen
  Prozess und keine Markerdatei.
- JSON enthält weiterhin Schema `1`, deterministisch leere Arrays, Pfad und
  Zeile; bei Lesefehlern bleibt stdout leer.

## Abnahmekriterien für eine spätere Umsetzung

- Die Beispieldeklaration `project-action() { ... }` wird für den
  ausgewählten Host als Funktion erkannt und getrennt von einem Alias
  ausgegeben.
- Text- und JSON-Ausgabe nennen den Quellpfad und die 1-basierte Zeile und
  halten lokale und Remote-Kontexte entsprechend dem vorhandenen Verhalten
  auseinander.
- Tests decken unterstützte Deklarationsformen, wiederholte Namen,
  Alias-/Funktionsnamen mit gleicher Schreibweise sowie mehrere Quellen ab.
- Negativtests belegen, dass die Analyse weder Dateiinhalt noch
  Funktionskörper ausführt. Bekannte Grenzen der statischen Erkennung sind
  dokumentiert.
- Bestehende Alias-Ausgabe, Override-Erkennung und JSON-Felder für Aliase
  behalten ihre bisherige Bedeutung.
