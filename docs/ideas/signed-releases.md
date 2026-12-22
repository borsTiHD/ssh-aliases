# Signed releases: concept

## Background

Release archives and `SHA256SUMS` are created in the same workflow job (`build`)
and are stored in the same places: as GitHub release assets and then on GitHub
Pages (see [Development and releases](../development-releases.md)).
The checksums detect transfer errors but not tampering: anyone who can replace
release assets or Pages can also replace the checksums.

- The `release` job checks the archives against `SHA256SUMS` from the same build
  before uploading them.
- `ssha-pages` checks the archives against `SHA256SUMS` from the same release.
- Release immutability prevents assets from being replaced later, but does not
  prove which workflow and commit they came from.
- The quick installation (`curl … | sh`) fully trusts the Pages domain.

Since the release archives are reproducible, a release can be verified
independently: check out the tag, rebuild it with the same Go version and
`SSHA_UPDATE_URL`, and compare the checksums (see
[Rebuilding a release](../development-releases.md#rebuilding-a-release)).
However, this requires a Go toolchain and is not a practical installation check
for ordinary users.

## When to reconsider

- The number of users grows, or `ssha` is used in environments with software
  provenance requirements.
- Security policies require proof of origin for the tools in use.
- A quick check with `gh attestation verify` should become part of the
  installation instructions.

## Possible direction

The goal would be cryptographically verifiable release provenance: `ssha-pages`
publishes only verified releases, and users can check the origin during
installation.

| Option | Advantages | Disadvantages |
|---|---|---|
| **GitHub Artifact Attestations** (`actions/attest-build-provenance`, SLSA provenance via GitHub OIDC) | No key management; identity = repository, workflow and ref; verification with `gh attestation verify` | Verification needs `gh` or a Sigstore client; entries in the public Sigstore transparency log |
| **cosign keyless** (Sigstore, GitHub OIDC) | No key management; standalone `.sig`/`.bundle` files next to the assets | Additional tool for verification; the transparency log is public |
| **cosign/minisign with a key** in an environment secret | Offline verification with an embedded public key | Key rotation, protecting the secret, distributing the public key |

Outline for Artifact Attestations:

1. The `build` job receives `id-token: write` and `attestations: write`. After
   `ci-build-release.sh`, it uses `actions/attest-build-provenance` to create an
   attestation for both archives and `ssha_<version>_SHA256SUMS`.
2. The `release` job optionally attaches the Sigstore bundle as an additional
   asset, so that verification is also possible without the GitHub API.
3. Before publishing, `ssha-pages` checks that the attestation matches the
   repository, the `release.yml` workflow and the tag (for example with
   `gh attestation verify --repo borsTiHD/ssh-aliases --signer-workflow …`).
   If it is missing or invalid, the Pages job fails.
4. The download page and installation instructions show the verification command
   for users who have `gh` installed.

## Open questions

- Is `gh attestation verify` sufficient, or should standalone signature files
  also be verifiable without `gh`?
- Who manages and rotates a key, and how is it replaced after a compromise?
- How are older, unsigned releases handled: no longer published below a minimum
  version, or explicitly marked as unsigned?
- Should the quick installation require signature verification, even though this
  needs an additional tool?

## Acceptance criteria for a future implementation

- Every new stable release has a verifiable signature.
- `ssha-pages` publishes only releases with a valid signature.
- Tests in `internal/update` cover valid, missing, incorrect and oversized
  signatures, as well as tampered `SHA256SUMS` with an old signature.
- A release run with a prerelease tag creates a valid attestation or signature.
- Users find signature verification instructions in the
  [installation guide](../website/installation.md); key or identity management
  is documented in [Development and releases](../development-releases.md).
