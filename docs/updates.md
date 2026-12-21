# Update-Prüfung

Bei einem gültigen SSH-Aufruf prüft ein versionierter Build, ob auf GitHub
Pages eine neuere Version in `version.json` steht. Das Ergebnis wird
zwischengespeichert (siehe [Zwischenspeicher](#zwischenspeicher)), sodass
höchstens alle vier Stunden eine Anfrage erfolgt. `ssha init bash|zsh` prüft
standardmäßig nicht, weil die optionale `eval`-Integration bei jedem
Shell-Start läuft und eine nicht erreichbare Adresse den Start sonst bis zu
zwei Sekunden verzögern würde. Wer den Hinweis auch beim Shell-Start möchte,
schaltet ihn bewusst ein (siehe unten); dabei gilt derselbe Zwischenspeicher.
HTTP-Caches werden zur Revalidierung aufgefordert. Eine Anfrage wartet
insgesamt höchstens zwei Sekunden einschließlich Weiterleitungen und
Antwortinhalt.

Ist eine neuere stabile Version verfügbar, erscheint ein Hinweis mit
installierter Version, neuer Version und Release-Link auf stderr.
Versionsnummern werden numerisch verglichen; etwa `v0.10.0` ist neuer als
`v0.9.0`. Ein stabiles `v1.0.0` ersetzt auch `v1.0.0-rc.1`, aber ein älteres
stabiles Release löst keinen Downgrade-Hinweis für einen neueren Release
Candidate aus. Es wird nichts automatisch heruntergeladen oder installiert.

Netzwerk-, TLS-, HTTP- und JSON-Fehler erzeugen eine Warnung auf stderr.
Danach folgt 30 Minuten lang keine weitere automatische Anfrage und keine
weitere Warnung.
SSH-Verbindungen und Hook-Erzeugung laufen trotzdem weiter; der SSH-Exitcode
bleibt unverändert. `--help`, `--version`, `list`, `doctor`, `completion`,
`init` ohne Opt-in, ungültige Aufrufe und unversionierte Entwicklungsbuilds
wie `dev` erzeugen keine Update-Anfragen.
Mit `ssha --check-updates` lässt sich die Prüfung manuell auslösen. Der Befehl
fragt immer direkt an, unabhängig vom Zwischenspeicher, und aktualisiert ihn.
Er meldet ein verfügbares Release samt Link oder bestätigt, dass die installierte
Version aktuell ist. Bei fehlender Konfiguration oder einem Netzwerkfehler
endet er mit einer Fehlermeldung.

## Zwischenspeicher

Das Ergebnis der letzten Anfrage liegt in
`$XDG_CACHE_HOME/ssha/update-check.json`, ohne `XDG_CACHE_HOME` in
`~/.cache/ssha/update-check.json`. Gespeichert werden Zeitpunkt,
Manifest-URL und die zuletzt gemeldete Version samt Release-Link, bei einem
Fehler nur dessen Zeitpunkt.

| Letztes Ergebnis | Wiederverwendet für | Verhalten in dieser Zeit |
|---|---|---|
| Erfolgreiche Anfrage | 4 Stunden | Keine Anfrage. Ist ein Update verfügbar, erscheint der Hinweis bei jedem Aufruf erneut. |
| Fehlgeschlagene Anfrage | 30 Minuten | Keine Anfrage, keine erneute Warnung. |

Danach wird wieder angefragt. Ein abgebrochener Aufruf (etwa mit Ctrl-C)
wird nicht als Fehler gespeichert. Der Vergleich mit der installierten
Version erfolgt bei jedem Aufruf neu; nach einem Update meldet `ssha` also
sofort den richtigen Stand. Eine geänderte `SSHA_UPDATE_URL` macht den
Zwischenspeicher ungültig.

Das Verzeichnis `ssha` wird mit Modus `0700` angelegt, die Datei mit `0600`
atomar ersetzt. Gehört das Verzeichnis nicht dem Benutzer, ist es ein Symlink
oder ist die Datei kein reguläres eigenes File, wird der Zwischenspeicher
nicht verwendet; Symlinks werden nie verfolgt. Unlesbare, beschädigte, zu
große oder unplausible Einträge (etwa mit Zeitstempel in der Zukunft) werden
ignoriert und durch die nächste Anfrage ersetzt. Probleme mit dem
Zwischenspeicher verhindern weder die Prüfung noch die Verbindung.
Zum Zurücksetzen genügt `rm ~/.cache/ssha/update-check.json` bzw. die Datei
unter `$XDG_CACHE_HOME`.

## Konfiguration

In CI gebaute Release-Binaries enthalten nur die öffentliche Manifest-URL,
keinen Token. Für lokale versionierte Builds oder einen geänderten
Pages-Endpunkt kann die URL zur Laufzeit gesetzt werden:

```sh
export SSHA_UPDATE_URL="https://borstihd.github.io/ssh-aliases/version.json"
```

Es sind ausschließlich HTTPS-Adressen ohne eingebettete Zugangsdaten erlaubt.
Die Anfrage sendet weder Token noch Browser-Anmeldung mit. Zum
Deaktivieren, etwa für Offline-Nutzung:

```sh
export SSHA_NO_UPDATE_CHECK=1
```

Zum Einschalten der Prüfung beim Shell-Start die Variable in der
Shell-Konfiguration **vor** der `eval "$(ssha init …)"`-Zeile exportieren:

```sh
export SSHA_INIT_UPDATE_CHECK=1
eval "$(ssha init zsh)"
```

Nur der Wert `1` schaltet die Prüfung ein. `SSHA_NO_UPDATE_CHECK=1` hat
Vorrang und deaktiviert auch diese Prüfung. Der Zwischenspeicher bleibt
dann unberührt.

Ein Build ohne eingebettete URL prüft nur, wenn `SSHA_UPDATE_URL` gesetzt ist.