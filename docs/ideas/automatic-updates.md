# Automatic updates: concept

## Background

`ssha --update` installs a release on request, and `ssha --check-updates` offers
it in a terminal (see [Updates](../website/updates.md)). Nothing is installed
without such a command.

## Precondition

[Signed releases](signed-releases.md) come first. Today, whoever can publish a
release can also publish matching checksums. With automatic updates, such a
release would reach all users unnoticed, in a tool that opens connections to
their servers. An Ed25519 signature of `ssha_SHA256SUMS` can be verified with the
Go standard library and an embedded public key. If the private key is stored in
GitHub, it gives only limited protection against a compromised repository.

## Possible direction

- `SSHA_AUTO_UPDATE=1` enables automatic updates. `SSHA_NO_UPDATE_CHECK=1` still
  disables everything.
- The update runs after the SSH session, so that it neither delays nor endangers
  the connection. The exit status of the session is preserved, and errors are
  only warnings.
- It uses the existing `update.Installer` with the same restrictions.
- `ssha init` never installs updates.

## Open questions

- Where is the private key stored, and how is it replaced after a compromise?
- Should a release have a minimum age before it is installed automatically?
- When, if ever, should automatic updates become the default?

## Acceptance criteria for a future implementation

- Releases without a valid signature are never installed automatically.
- Failed, interrupted or impossible updates change neither the session nor its
  exit status.
- Parallel sessions cannot damage the installed binary.
