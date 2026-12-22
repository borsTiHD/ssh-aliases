# Login-Shell-Kompatibilität: Leitidee

## Status

Unverbindliche Ideenskizze. Der aktuelle Start als interaktive, nicht als
Login gestartete Remote-Bash bleibt der Standard.

## Ausgangspunkt

Die Verbindung startet mit `bash --rcfile ... -i`. Damit wird die Remote-Bash
interaktiv, aber nicht als Login-Shell ausgeführt. Ausgaben aus
Authentifizierungsbanner und MOTD können deshalb von `ssh <host>` abweichen.
Insbesondere spätere Ausgaben aus Login-Profilen oder Ansible-Hooks können
fehlen. Diese Abweichung ist in der [Nutzerdoku](../website/troubleshooting.md#banner-or-motd-differs-from-ordinary-ssh)
beschrieben.

## Mögliche Richtung

Eine optionale Login-Kompatibilität könnte die normale Bash-Login-Initialisierung
des Zielservers zusätzlich berücksichtigen. Sie sollte zunächst auf Bash
beschränkt sein und den bestehenden Modus nicht ersetzen. Ein möglicher
Schalter wie `--login-shell` ist nur ein Arbeitsname; vor einer Umsetzung muss
ein kleiner Prototyp klären, welche Bash-Aufrufvariante die gewünschte
Initialisierung tatsächlich erhält.

Entscheidend ist nicht nur, dass Startdateien ausgeführt werden, sondern dass
`ssha` ihre Ausgabe im selben interaktiven Terminal sichtbar macht und
anschliessend die Aliasdatei in der erwarteten Reihenfolge lädt.

## Offene technische Fragen

- Login-Profile sourcen häufig selbst `~/.bashrc`. Die bestehende Aliasdatei
  bindet diese Datei ebenfalls ein. Eine neue Variante darf sie nicht
  unbeabsichtigt doppelt ausführen.
- Profilskripte können Seiteneffekte haben, abbrechen oder zusätzliche
  Rückfragen stellen. Im Login-Modus ist dieses Verhalten wie bei normalem
  SSH vom Zielserver abhängig.
- Verzögerte Hintergrundausgaben müssen sichtbar bleiben, ohne dass `ssha`
  künstlich MOTD-Text nachdruckt oder den interaktiven Prozess vorzeitig
  beendet.
- Signalweitergabe, Exitstatus und Remote-Cleanup müssen auch dann erhalten
  bleiben, wenn Login-Profile Fehler liefern oder die Shell ersetzt wird.
- Der Zielserver kann eine andere Login-Shell konfiguriert haben. Ob diese
  Funktion ausdrücklich Bash-Login-Profile oder die konfigurierte Shell
  verwenden soll, muss vor Implementierung entschieden werden.

## Vorgeschlagener Umfang

- Bestehender Nicht-Login-Modus bleibt der unveränderte Standard.
- Login-Kompatibilität wird explizit pro Aufruf aktiviert; keine Änderung an
  Remote-Profilen und keine dauerhafte Installation auf dem Server.
- Keine automatische Neuerkennung oder Nachbildung von MOTD-Ausgaben.
- Eine mögliche spätere Konfiguration in `~/.ssh/config` erst dann erwägen,
  wenn der einmalige Schalter praktisch nicht ausreicht.

## Abnahmekriterien für eine spätere Umsetzung

- Fake-SSH-Tests belegen Argumente, Reihenfolge der Aliasdatei und unveränderten
  Standardmodus.
- Ein autorisierter Testhost prüft Login-Profil, `.bashrc`, verzögerte
  Ansible-Ausgabe, Host-Key-/Passwort-Rückfragen, Ctrl-C und normales `exit`.
- Profilinhalte werden nicht lokal interpretiert und Remote-Profile nicht
  verändert.
- Ein Fehler im Login-Modus erhält den definierten Exitstatus und räumt
  die Sessiondatei best effort auf. Auch im Login-Modus muss die Datei sich
  beim vollständigen Einlesen selbst löschen (siehe [Verbindungsablauf](../website/connection.md#two-ssh-connections)).
- Die Dokumentation erklärt, dass Login-Profile zusätzliche Befehle und
  Seiteneffekte ausführen können.