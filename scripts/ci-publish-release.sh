#!/usr/bin/env bash
# Publishes the assets in dist/ as the GitHub release of an existing tag. Runs
# in the Release workflow with GH_TOKEN and GH_REPO.
set -euo pipefail

if [ "$#" -ne 1 ]; then
  echo "Usage: bash scripts/ci-publish-release.sh vMAJOR.MINOR.PATCH[-prerelease]" >&2
  exit 1
fi
: "${GH_REPO:?GH_REPO must be set to owner/repository}"

tag="$1"
cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../dist"
assets=(ssha_linux_amd64.tar.gz ssha_linux_arm64.tar.gz ssha_SHA256SUMS install.sh version.json)

# Installed clients and the website rely on every asset of the latest release.
for asset in "${assets[@]}"; do
  if [ ! -s "$asset" ]; then
    echo "Release asset is missing or empty: $asset" >&2
    exit 1
  fi
done
sha256sum --strict -c ssha_SHA256SUMS
if ! grep -qxF "  \"version\": \"$tag\"," version.json || ! grep -qxF "VERSION=$tag" install.sh; then
  echo "version.json and install.sh must be built for $tag" >&2
  exit 1
fi

published="$(gh api --paginate "repos/$GH_REPO/releases?per_page=100" \
  --jq '.[] | select(.draft == false and .prerelease == false) | .tag_name')"
highest="$(grep -E '^v[0-9]+\.[0-9]+\.[0-9]+$' <<<"$published" | sort -V | tail -n 1 || true)"

latest=false
flags=(--latest=false)
if [[ "$tag" == *-* ]]; then
  flags+=(--prerelease)
elif [ "$(printf '%s\n' "$highest" "$tag" | sort -V | tail -n 1)" = "$tag" ]; then
  latest=true
  flags=(--latest)
fi
# A fix for an older version has no meaningful range from the highest one.
if [ -n "$highest" ] && { "$latest" || [[ "$tag" == *-* ]]; }; then
  flags+=(--notes-start-tag "$highest")
fi

gh release create "$tag" --verify-tag --title "ssha $tag" \
  --notes "Static Linux binaries for amd64 and arm64 with SHA-256 checksums." \
  --generate-notes "${flags[@]}" "${assets[@]}"

echo "latest=$latest" >> "${GITHUB_OUTPUT:-/dev/stdout}"
