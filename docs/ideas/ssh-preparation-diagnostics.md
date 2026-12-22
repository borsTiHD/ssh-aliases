# SSH-Diagnosen der Vorbereitung bündeln

## Status

Unverbindlicher Ideenplan für eine spätere Umsetzung. Der bestehende
Verbindungsablauf und die direkte Ausgabe bleiben vorerst unverändert.

## Ausgangspunkt

`ssha` startet SSH für den Alias-Upload und danach für die interaktive
Remote-Sitzung. Ein konfigurierter Proxy kann zusätzliche SSH-Prozesse starten.
Dadurch können gleiche Warnungen mehrfach erscheinen, beispielsweise die
Post-Quanten-Warnung neuerer OpenSSH-Clients. Diese stammt vom Client und
betrifft den ausgehandelten Schlüsselaustausch, nicht die OpenSSL-Version
allein oder eine vom Server ausgegebene MOTD.

Der Upload verwendet bereits `LogLevel=ERROR`; dadurch unterdrückte Meldungen
lassen sich nachträglich nicht sammeln. Ein Proxy-Prozess übernimmt die
Optionen des äußeren SSH-Aufrufs nicht automatisch. Die konkrete Anzahl und
Herkunft der Meldungen hängt deshalb von der SSH-/Proxy-Konfiguration ab.
Siehe [Verbindungsablauf](../website/connection.md).

## Ziel

Diagnosen technischer Hilfsverbindungen übersichtlicher darstellen, ohne
Warnungen dauerhaft abzuschalten oder Authentifizierungsabläufe zu stören.
Die Aufbereitung soll möglichst unabhängig von konkreten OpenSSH-Warntexten
sein. Identische Meldungen könnten mit Wiederholungsanzahl gebündelt werden,
bevor `ssha` die interaktive Verbindung startet.

## Mögliche Ansätze

1. **Direkte Ausgabe mit klarer Phasentrennung:** Bestehende Statuszeilen bei
   Bedarf verständlicher gestalten. Das ist der risikoärmste Ansatz, reduziert
   aber keine Wiederholungen.
2. **Optional gepufferte Vorbereitung:** Diagnoseausgaben des Upload-Prozesses
   im Speicher sammeln und nach dessen Ende, vor der interaktiven Verbindung,
   als Vorbereitungsdiagnosen ausgeben. Bei Fehlern erscheinen die Diagnosen
   vor der abschließenden Fehlermeldung. Wiederholungen nur dann zusammenfassen,
   wenn eine verlässliche Einheit dafür festgelegt werden kann.

Beispiel für einen möglichen gebündelten Modus:

```text
ssha: SSH-Diagnosen der Vorbereitung:
<unveränderter Meldungsblock>
ssha: Identische Meldung insgesamt 2-mal empfangen.
ssha: [3/3] Opening interactive SSH session...
```

Die interaktive Verbindung bleibt bei beiden Ansätzen ungefiltert. Sie kann
erneut dieselbe Warnung ausgeben. Eine Garantie „nur einmal pro ssha-Aufruf“
gehört deshalb nicht zu diesem begrenzten Vorschlag.

## Grenzen und Risiken

- stderr enthält keine strukturierten Warnungsobjekte. Zeilengrenzen liefern
  keine verlässlichen Grenzen mehrzeiliger Meldungen; zeilenweises Entfernen
  kann Texte verfälschen. Proxy-Ausgaben können sich außerdem vermischen.
- Identischer Text kann unterschiedliche Verbindungen betreffen. Eine
  Wiederholungsanzahl bewahrt diesen Hinweis, ersetzt aber keine Zuordnung
  zu Jump-Host oder Zielserver. Keine Host-Zuordnung aus dem Text erraten.
- stderr kann MFA-Anweisungen und andere zeitkritische Hinweise enthalten.
  Puffern kann notwendige Informationen verstecken, während der Prozess
  auf Eingaben wartet. Auch Rückfragen ohne abschließenden Zeilenumbruch
  müssen berücksichtigt werden.
- Normales OpenSSH kann Passwort-, Key-Passphrase- und Keyboard-Interactive-
  Abfragen bereits heute über das lokale Terminal abwickeln, obwohl stdin
  beim Upload Alias-Daten transportiert. `-T` deaktiviert nur das entfernte
  Pseudo-Terminal. Das garantiert jedoch nichts für beliebige Proxy-Programme,
  die eigene Ein-/Ausgabewege oder stdin für Benutzereingaben verwenden.
- Direkt über das Terminal ausgegebene Hinweise werden durch einen
  stderr-Sammler nicht automatisch erfasst. Eine vollständige Sammlung aller
  beteiligten Programme ist damit nicht garantiert.

## Vorgehen vor einer Umsetzung

1. Ausgabewege mit direktem SSH, ProxyJump und eigenem ProxyCommand untersuchen.
   Dabei Passwort, Key-Passphrase, MFA und Host-Key-Bestätigung einbeziehen.
2. Mit einem kleinen Prototyp prüfen, ob eine generische Pufferung bei den
   unterstützten Authentifizierungswegen überhaupt sicher bedienbar bleibt.
   Ohne diesen Nachweis direkte Ausgabe beibehalten; keine heuristische
   Erkennung sicherheitsrelevanter Rückfragen als vermeintliche Garantie.
3. Meldungseinheit und Vergleichsregel festlegen. Text nicht normalisieren,
   um unterschiedliche Diagnosen künstlich gleichzumachen. Im Zweifel
   unverändert ausgeben statt deduplizieren.
4. Festlegen, ob der Nutzen einen explizit aktivierbaren Puffermodus
   rechtfertigt. Keine neuen Schalter oder Konfigurationsformate vorab zusagen.
5. Entscheiden, ob `LogLevel=ERROR` für diesen Modus beibehalten wird.
   Eine Änderung würde bisher unsichtbare Diagnosen und Banner sichtbar machen
   und muss als bewusste Verhaltensänderung dokumentiert werden.

## Abnahmekriterien für eine spätere Umsetzung

- Der Standardmodus bleibt unverändert; die interaktive Sitzung wird weder
  gepuffert noch nach Warntexten gefiltert.
- Tests mit Fake-SSH und kontrollierten Proxy-Prozessen prüfen Reihenfolge,
  identische und unterschiedliche mehrzeilige Diagnosen, fragmentierte
  Schreibvorgänge sowie Ausgabe ohne abschließenden Zeilenumbruch.
- Unterdrückte Wiederholungen erhalten eine korrekte Anzahl. Nicht sicher
  zuordenbare Ausgaben bleiben erhalten; stdout wird nicht als Diagnose
  interpretiert oder dedupliziert.
- Terminalgestützte Tests prüfen Passwort, MFA, Host-Key-Bestätigung und
  Key-Passphrase. Ein Hinweis vor einer notwendigen Eingabe darf nicht bis
  zum Prozessende unsichtbar bleiben. Nicht unterstützte Konstellationen
  müssen ausdrücklich beschrieben werden.
- Bei Upload-Fehler, Abbruch oder Signal gehen bereits gesammelte Diagnosen
  nicht verloren. Exitstatus, Signalweitergabe und Remote-Cleanup bleiben
  erhalten; es gibt keine zusätzlichen Verbindungsversuche.
- Sammlung nur mit festem Speicherlimit und ohne persistente Diagnosedateien.
  Bei Erreichen des Limits vollständig und sichtbar auf direkte Ausgabe
  wechseln, ohne Daten zu verwerfen oder Ausgaben doppelt zu zählen.
  Passwörter und MFA-Antworten werden nicht mitgeschnitten.
- Die Verbindungsdokumentation erklärt Grenzen, Aktivierung und mögliche
  Wiederholungen beim anschließenden interaktiven Verbindungsaufbau.
