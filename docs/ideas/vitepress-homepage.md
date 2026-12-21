# VitePress als Startseite: Leitidee

## Ausgangspunkt

GitHub Pages veröffentlicht zwei Oberflächen nebeneinander: die schlanke
Download-Startseite unter `/` (aus `cmd/ssha-pages/index.html`) und die
englische VitePress-Doku unter `/docs/` (siehe
[Entwicklung und Releases](../development-releases.md)). Alle Erklärungen und
Installationshilfen liegen bereits in VitePress; die Download-Seite ist nur
noch ein paralleler Einstieg. Release-Auswahl, Prüfsummen, Manifest und
Installer sind unabhängig vom Frontend und werden aus denselben
Go-Befehlsgeneratoren erzeugt.

## Wann neu bewerten?

- Inhalte der Download-Seite und der Doku laufen auseinander, oder die
  doppelte Pflege kostet spürbar Aufwand.
- Die Doku-Startseite soll der einzige Einstieg für Nutzer werden.

## Mögliche Richtung

1. VitePress-Startseite nach `/` verschieben und `base` sowie alle Links
   anpassen.
2. Bestehende `/docs/`-Links mit getesteten Weiterleitungen oder
   Kompatibilitätsseiten erhalten.
3. Die Download-Startseite erst ablösen, wenn Barrierefreiheit,
   Architekturwahl, Installationsanleitung und Nutzbarkeit ohne JavaScript in
   VitePress abgenommen sind.
4. `/version.json`, `/install.sh` und `/downloads/` unverändert weiterführen,
   da installierte Binaries und kopierte Befehle diese Adressen verwenden.

## Offene Fragen

- Reichen statische Weiterleitungsseiten auf GitHub Pages, oder braucht es
  dauerhaft Kompatibilitätsseiten unter `/docs/`?
- Soll die deutsche Download-Seite ersatzlos entfallen, oder braucht die
  englische Doku eine deutsche Kurzanleitung?

## Abnahmekriterien für eine spätere Umsetzung

- `/` zeigt die VitePress-Startseite mit beiden Architektur-Downloads und
  allen Installationswegen, auch ohne JavaScript.
- Alte `/docs/`-Adressen führen ohne Fehlerseite zum passenden Inhalt.
- `version.json`, `install.sh` und `downloads/` behalten Adresse und Inhalt;
  `cmd/ssha-pages` prüft Herkunft und Prüfsummen wie bisher.
