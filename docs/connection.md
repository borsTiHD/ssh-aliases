# Verbindung, Cleanup und Fehler

Während des Verbindungsaufbaus zeigt `ssha` den jeweils beginnenden Schritt
auf stderr an:

```text
ssha: [1/3] Preparing local aliases...
ssha: [2/3] Preparing remote cache and uploading aliases (SSH connection)...
ssha: [3/3] Opening interactive SSH session...
```

Bei konfigurierter automatischer Update-Prüfung erscheint davor
`ssha: Checking for updates...`, sofern tatsächlich eine Anfrage erfolgt
(nicht bei unversionierten Builds wie `dev` und nicht, solange ein
zwischengespeichertes Ergebnis gilt, siehe [Update-Prüfung](updates.md)).
Die Statuszeilen zeigen die
aktuelle Phase,
keinen prozentualen Fortschritt und noch keinen erfolgreichen Abschluss.
Sie verwenden bewusst keine Animation oder Cursor-Steuerung, damit
Passwort-/Host-Key-Rückfragen, Banner und Fehlermeldungen von OpenSSH
unverändert bedienbar bleiben. Nach dem Start des interaktiven SSH-Prozesses
gibt `ssha` keine weiteren Fortschrittsmeldungen aus.
Die Statuszeilen erscheinen auch bei umgeleitetem stderr; stdout und die
Ausgaben von `list`, `init`, `--help` und `--version` bleiben unverändert.

Der Ablauf verwendet zwei SSH-Verbindungen, bei Passwort oder MFA also zwei
Anmeldungen; mit [SSH-Multiplexing](#weniger-anmeldungen-mit-ssh-multiplexing)
genügt eine:

1. Programm, Ziel und Quellen prüfen und die Alias-Daten im Speicher
   zusammenstellen. Lokal wird keine Datei geschrieben.
2. Mit `ssh -T -o LogLevel=ERROR` den privaten Remote-Cache
   `~/.cache/ssh-aliases` (`0700`) vorbereiten, alte, nicht gesperrte eigene
   Dateien best effort aufräumen und die Alias-Daten über stdin exklusiv als
   neue Session-Datei mit Modus `0600` speichern. Stimmt die empfangene Größe
   nicht, wird die Datei entfernt und der Schritt schlägt fehl. `-T`
   verhindert ein Pseudo-Terminal auch bei `RequestTTY force` in
   `~/.ssh/config`, damit die Alias-Daten unverändert ankommen.
3. Mit `ssh -t` eine interaktive `bash --rcfile ... -i` starten.
   stdin, stdout und stderr werden direkt mit OpenSSH verbunden. Die erste
   Zeile der Session-Datei löscht sie wieder: Bash liest eine `--rcfile`
   vollständig ein, bevor sie Befehle daraus ausführt, und braucht sie danach
   nicht mehr. Während der Sitzung liegt die Datei also nicht mehr auf dem
   Remote-Host.
4. Der Remote-Wrapper entfernt die Datei am Ende per Trap, falls Bash sie
   nicht gelesen hat, und erhält dabei den primären Exit-Status.

Passwort- und Host-Key-Rückfragen liest OpenSSH vom Terminal, nicht von
stdin; die Übertragung über stdin beeinflusst sie nicht. Remote-Startdateien,
die bei nicht-interaktiven SSH-Befehlen von stdin lesen, würden Alias-Daten
verbrauchen; die Größenprüfung meldet das als `incomplete alias upload`.

Der Remote-Cache muss dem Benutzer gehören und darf selbst kein Symlink
sein. Dateinamen beginnen mit `ssha-v1-` und sind pro Session eindeutig.
Alte reguläre Dateien desselben Benutzers mit dem Namensmuster
`ssha-v1-*.aliases` werden mit `find -mtime +1` bereinigt, ebenso alte leere
Sperrverzeichnisse `ssha-v1-*.aliases.active` früherer Versionen.
Das bedeutet abgerundete Tagesintervalle (frühestens nach 48 Stunden),
**nicht exakt älter als 24 Stunden**. Fremde Namen bleiben unangetastet.
Weil sich Session-Dateien beim Start der Remote-Bash selbst löschen, betrifft
das nur Reste abgebrochener Verbindungen; eine Sperre ist nicht nötig.

Notwendige Vorbereitung darf nicht fehlschlagen; nur Altersbereinigung ist
best effort, mit sichtbarer Warnung bei Fehlern. Es gibt keine automatische
zusätzliche SSH-Verbindung nach einem Verbindungsfehler.
Ein fehlgeschlagener oder unvollständiger Upload entfernt die angefangene
Remote-Datei. Ein harter Abbruch (etwa `SIGKILL` oder Absturz) zwischen
erfolgreichem Upload und Start der Remote-Bash kann eine Remote-Datei bis
zur nächsten Altersbereinigung hinterlassen; danach ist sie bereits gelöscht.
Lokal bleiben keine Dateien zurück.

Normale Ausgabe geht nach stdout, Fehler/Warnungen nach stderr.
Lokale Fehler liefern Status 1, SSH-Fehler deren unveränderten Status
(z. B. SSH-Verbindungsfehler 255, ein unvollständiger Upload 1); Signale werden als `128 + Signalnummer`
abgebildet. Den Exit-Status der interaktiven Sitzung reicht `ssha` ohne
eigene Fehlermeldung durch, etwa wenn der letzte Remote-Befehl vor dem
Abmelden fehlgeschlagen ist. Meldungen dazu kommen nur von Remote-Shell oder
OpenSSH. HUP, INT und TERM werden an den laufenden OpenSSH-Prozess
weitergereicht. Reagiert der Prozess
nicht, beendet Go ihn nach zwei Sekunden. In einer interaktiven Sitzung
verwaltet OpenSSH das Terminal; Ctrl-C wird normalerweise remote verarbeitet.

## Weniger Anmeldungen mit SSH-Multiplexing

Upload und Session sind zwei getrennte SSH-Verbindungen. Mit
Connection-Multiplexing von OpenSSH nutzt die Session die bereits angemeldete
Upload-Verbindung mit; weitere `ssha`-Aufrufe zum selben Ziel innerhalb der
Haltezeit brauchen gar keine neue Anmeldung. `ssha` setzt dafür bewusst keine
Optionen selbst; die Einstellung gehört wie alle SSH-Optionen in
`~/.ssh/config`, etwa:

```text
Host *
  ControlMaster auto
  ControlPath ~/.ssh/cm-%C
  ControlPersist 10m
```

`ControlPersist` ist für `ssha` nötig: Der kurze Upload-Aufruf wird zum
Master und endet vor der Session. Ohne Haltezeit schließt er die Verbindung
mit, und die Session meldet sich erneut an. `ControlMaster yes` oder `ask`
verwendet keine bestehende Verbindung wieder; dafür ist `auto` (oder
`autoask`) nötig. `ssha doctor <host>` zeigt an, ob das für das Ziel
wirksam ist.

Abwägungen vor dem Aktivieren:

- Wer auf die Socket-Datei zugreifen kann (derselbe Benutzer oder root), nutzt
  die Verbindung während der Haltezeit ohne erneute Anmeldung, also auch ohne
  erneute MFA-Abfrage. Interne Sicherheitsvorgaben können das untersagen.
- Nach Netzwechsel oder VPN-Abbruch kann ein alter Master hängen; neue
  Aufrufe warten dann. `ssh -O exit <host>` beendet ihn.
- Optionen wie Agent- oder Port-Forwarding legt die erste Verbindung fest.

## Banner und MOTD

Vorbereitung und Upload verwenden `LogLevel=ERROR`, nicht `ssh -q`; Fehler
bleiben sichtbar. Die Hauptverbindung hat die normale SSH-Ausgabe. SSH-Authentifizierungsbanner und MOTD sind verschieden:
Die Remote-Bash ist interaktiv, aber keine Login-Shell. MOTD und
Login-Hinweise können deshalb von `ssh <host>` abweichen. Es werden weder
Remote-Profile geändert noch MOTD-Texte künstlich nachgedruckt.