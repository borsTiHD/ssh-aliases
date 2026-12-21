# Sicherheitsrichtlinie

## Unterstützte Versionen

Sicherheitskorrekturen erscheinen ausschließlich im jeweils neuesten stabilen
Release. Ältere Versionen und Prereleases erhalten keine Korrekturen.
Aktualisiere bei einer Meldung zuerst auf die
[neueste Version](https://borstihd.github.io/ssh-aliases/).

## Schwachstelle melden

Bitte melde Schwachstellen **nicht** über öffentliche Issues, Pull Requests
oder Diskussionen. Nutze stattdessen die private Meldung über GitHub:
[Report a vulnerability](https://github.com/borsTiHD/ssh-aliases/security/advisories/new).

Hilfreich sind:

- betroffene Version (`ssha --version`) und Plattform,
- Beschreibung, Auswirkung und Voraussetzungen,
- reproduzierbare Schritte oder ein Proof of Concept ohne echte Hosts,
  Zugangsdaten oder personenbezogene Daten.

Die Meldung wird vertraulich behandelt. Eine Korrektur wird zusammen mit
einem Security Advisory veröffentlicht; auf Wunsch wirst du darin genannt.

## Abgrenzung

Alias-Dateien sind bewusst vertrauenswürdiger Shell-Code und werden auf dem
Zielsystem ausgeführt. Dass eigene Alias-Dateien beliebige Befehle ausführen
können, ist daher keine Schwachstelle. Verbindung, Authentifizierung und
Host-Key-Prüfung übernimmt OpenSSH; Schwachstellen darin bitte an das
OpenSSH-Projekt melden.
