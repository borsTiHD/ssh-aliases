# CLI-Framework: Leitidee für später

## Aktueller Stand

`ssha` behält vorerst seinen kleinen eigenen Argument-Dispatcher. Ein Framework wie `urfave/cli` wäre heute vor allem zusätzliche Abhängigkeit und Anpassungsarbeit, ohne die eigentliche SSH- oder Alias-Logik zu vereinfachen.

## Wann neu bewerten?

Die Frage lohnt sich erneut, wenn die CLI deutlich mehr Befehle oder Optionen bekommt oder wenn generierte Hilfe, Shell-Completion und konsistente Argumentvalidierung echten Mehrwert bringen. Für den einzelnen `--bootstrap`-Schalter von `ssha-pages` ist ein Framework weiterhin nicht nötig.

## Mögliche Richtung

Falls ein Framework eingeführt wird, sollte es die Benutzerschnittstelle in `cmd/ssha` strukturieren. `internal/ssha` bleibt für SSH-Verhalten, Alias-Dateien, Updates und deren Tests zuständig. Für neue Entwicklung wäre `github.com/urfave/cli/v3` zu prüfen; das Framework sollte nicht in die Fachlogik durchsickern.

## Verhalten, das erhalten bleiben muss

- Ein SSH-Ziel bleibt der normale Positionsaufruf: `ssha <[user@]host>`.
- `list` und `init` bleiben reservierte Befehle; `ssha -- list` und `ssha -- init` müssen weiterhin gleichnamige SSH-Ziele erreichen.
- Zielvalidierung, Ausgabe auf stdout/stderr, Update-Prüfung, Signalbehandlung und Exit-Codes bleiben unter Kontrolle der bestehenden App- und Prozessgrenzen.
- Tests müssen die Argumentfälle und die injizierbaren Ein-/Ausgaben weiter ohne echte SSH-Verbindung prüfen können.

Eine Einführung sollte erst erfolgen, wenn der erwartete Nutzen diese Komplexität rechtfertigt und die genannten CLI-Verträge durch Regressionstests abgesichert sind.