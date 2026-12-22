# Signierte Releases: Leitidee

## Ausgangspunkt

Release-Archive und `SHA256SUMS` entstehen im selben Workflow-Job (`build`)
und liegen an denselben Orten: als Assets des GitHub-Release und danach auf
GitHub Pages (siehe [Entwicklung und Releases](../development-releases.md)).
Die Prüfsummen erkennen Übertragungsfehler, aber keine Manipulation: Wer
Release-Assets oder Pages ersetzen kann, kann auch die Prüfsummen ersetzen.

- Der Job `release` prüft die Archive vor dem Upload gegen `SHA256SUMS` aus
  demselben Build.
- `ssha-pages` prüft die Archive gegen `SHA256SUMS` aus demselben Release.
- Unveränderliche Releases (Release Immutability) verhindern das
  nachträgliche Ersetzen von Assets, belegen aber nicht, aus welchem Workflow
  und Commit sie stammen.
- Die Schnellinstallation (`curl … | sh`) vertraut der Pages-Domain
  vollständig.

Seit die Release-Archive reproduzierbar sind, lässt sich ein Release
unabhängig prüfen: Tag auschecken, mit derselben Go-Version und
`SSHA_UPDATE_URL` nachbauen und die Prüfsummen vergleichen (siehe
[Release nachbauen](../development-releases.md#release-nachbauen)). Das
braucht aber eine Go-Toolchain und ist für normale Benutzer keine
praktikable Installationsprüfung.

## Wann neu bewerten?

- Die Nutzerzahl wächst, oder `ssha` wird in Umgebungen mit Vorgaben zur
  Software-Herkunft eingesetzt.
- Sicherheitsvorgaben verlangen einen Herkunftsnachweis für eingesetzte
  Werkzeuge.
- Die schnelle Prüfung mit `gh attestation verify` soll Teil der
  Installationsanleitung werden.

## Mögliche Richtung

Ziel wäre, dass die Herkunft eines Releases kryptografisch nachweisbar ist,
`ssha-pages` nur verifizierte Releases veröffentlicht und Benutzer die
Herkunft bei der Installation prüfen können.

| Option | Vorteile | Nachteile |
|---|---|---|
| **GitHub Artifact Attestations** (`actions/attest-build-provenance`, SLSA-Provenance über GitHub-OIDC) | Kein Schlüsselmanagement; Identität = Repository, Workflow und Ref; Prüfung mit `gh attestation verify` | Prüfung benötigt `gh` oder einen Sigstore-Client; Einträge im öffentlichen Sigstore-Transparenzlog |
| **cosign keyless** (Sigstore, GitHub-OIDC) | Kein Schlüsselmanagement; eigenständige `.sig`/`.bundle`-Dateien neben den Assets | Zusätzliches Werkzeug beim Prüfen; Transparenzlog ist öffentlich |
| **cosign/minisign mit Schlüssel** in einem Environment-Secret | Prüfung offline mit eingebettetem öffentlichem Schlüssel | Schlüsselrotation, Schutz des Secrets, Verteilung des öffentlichen Schlüssels |

Skizze für Artifact Attestations:

1. Der Job `build` erhält `id-token: write` und `attestations: write` und
   erzeugt nach `release.sh` mit `actions/attest-build-provenance` eine
   Attestierung für beide Archive und `ssha_<version>_SHA256SUMS`.
2. Der Job `release` hängt das Sigstore-Bundle optional zusätzlich als Asset
   an, damit eine Prüfung auch ohne GitHub-API möglich ist.
3. `ssha-pages` prüft vor der Veröffentlichung, ob die Attestierung zu
   Repository, Workflow `release.yml` und Tag passt (etwa über
   `gh attestation verify --repo borsTiHD/ssh-aliases --signer-workflow …`).
   Fehlt sie oder ist sie ungültig, schlägt der Pages-Job fehl.
4. Download-Seite und Installationsanleitung zeigen den Prüfbefehl, wenn
   `gh` lokal vorhanden ist.

## Offene Fragen

- Reicht `gh attestation verify` als Prüfweg, oder sollen eigenständige
  Signaturdateien auch ohne `gh` prüfbar sein?
- Wer verwaltet und rotiert einen Schlüssel, und wie läuft der Wechsel bei
  einer Kompromittierung?
- Wie werden ältere, unsignierte Releases behandelt: ab einer Mindestversion
  nicht mehr veröffentlichen oder ausdrücklich als unsigniert kennzeichnen?
- Soll die Schnellinstallation die Signatur verpflichtend prüfen, obwohl dafür
  ein zusätzliches Werkzeug nötig ist?

## Abnahmekriterien für eine spätere Umsetzung

- Jedes neue stabile Release hat eine überprüfbare Signatur.
- `ssha-pages` veröffentlicht nur Releases mit gültiger Signatur.
- Tests in `internal/update` decken gültige, fehlende, falsche und zu große
  Signaturen sowie manipulierte `SHA256SUMS` mit alter Signatur ab.
- Ein Release-Lauf mit Prerelease-Tag erzeugt eine gültige Attestierung bzw. Signatur.
- Benutzer finden in der [Installationsanleitung](../website/installation.md) eine
  Anleitung zur Signaturprüfung; Schlüssel- bzw. Identitätsverwaltung ist in
  [Entwicklung und Releases](../development-releases.md) dokumentiert.
