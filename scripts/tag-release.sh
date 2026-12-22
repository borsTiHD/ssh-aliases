#!/usr/bin/env bash
set -euo pipefail

remote=origin
branch=main

usage() {
  cat <<'EOF'
Create and push the next release tag. The pushed tag starts the Release
workflow on GitHub, which builds and publishes that version.

Usage: scripts/tag-release.sh [--dry-run] patch|minor|major

  patch          bug fixes only:       v1.2.3 -> v1.2.4
  minor          new features:         v1.2.3 -> v1.3.0
  major          incompatible changes: v1.2.3 -> v2.0.0

  -n, --dry-run  run all checks and show the next version, but create no tag
  -h, --help     show this help

The next version is based on the highest stable vMAJOR.MINOR.PATCH tag on the
remote. Before asking for confirmation, the script checks that:

  - main is checked out without uncommitted or untracked files
  - main matches origin/main (nothing to pull, nothing to push)
  - there are commits since the last release
  - the new tag is unused and the remote accepts a push (dry run)
  - CI succeeded for the commit (only a warning if the status is unavailable)

GITHUB_TOKEN is optional and only used to read the CI status, for example when
the hourly limit for anonymous GitHub API requests is used up.

Prerelease tags such as v1.2.3-rc.1 must still be created manually.
EOF
}

fail() {
  printf 'Error: %s\n' "$1" >&2
  shift
  if [ "$#" -gt 0 ]; then
    printf '  %s\n' "$@" >&2
  fi
  exit 1
}

ok() { printf '  ok    %s\n' "$1"; }
warn() { printf '  warn  %s\n' "$1"; }

bump=
dry_run=false
if [ "$#" -eq 0 ]; then
  usage
  exit 0
fi
for arg in "$@"; do
  case "$arg" in
    -h | --help)
      usage
      exit 0
      ;;
    -n | --dry-run) dry_run=true ;;
    patch | minor | major)
      [ -z "$bump" ] || fail "specify only one of patch, minor or major"
      bump="$arg"
      ;;
    *) fail "unknown argument: $arg" "Run scripts/tag-release.sh --help for usage." ;;
  esac
done
[ -n "$bump" ] || fail "specify patch, minor or major"

cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.."

echo "Checking the repository ..."

current="$(git symbolic-ref --quiet --short HEAD || true)"
[ "$current" = "$branch" ] ||
  fail "releases are tagged on $branch, but ${current:-a detached HEAD} is checked out" \
    "Run: git switch $branch"

changes="$(git status --porcelain)"
[ -z "$changes" ] ||
  fail "the working tree has uncommitted or untracked files; commit or stash them first" "$changes"
ok "$branch is checked out and clean"

git fetch --quiet "$remote" "+refs/heads/$branch:refs/remotes/$remote/$branch" ||
  fail "cannot fetch $branch from $remote"
head="$(git rev-parse HEAD)"
behind="$(git rev-list --count "$head..refs/remotes/$remote/$branch")"
ahead="$(git rev-list --count "refs/remotes/$remote/$branch..$head")"
if [ "$behind" -gt 0 ] && [ "$ahead" -gt 0 ]; then
  fail "$branch and $remote/$branch have diverged ($ahead local, $behind remote commits)" \
    "Reconcile them first, for example with: git pull --rebase"
elif [ "$behind" -gt 0 ]; then
  fail "$branch is $behind commit(s) behind $remote/$branch" "Run: git pull --ff-only"
elif [ "$ahead" -gt 0 ]; then
  fail "$branch has $ahead commit(s) that are not on $remote" \
    "Push them and wait for CI before tagging a release."
fi
ok "$branch matches $remote/$branch"

# The remote tags decide the version, so stale or local-only tags do not matter.
remote_tags="$(git ls-remote --tags "$remote")" || fail "cannot list the tags on $remote"
latest="$(sed -nE 's#^[0-9a-f]+[[:space:]]refs/tags/(v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*))$#\1#p' \
  <<<"$remote_tags" | LC_ALL=C sort -V | tail -n 1)"
latest_commit=
if [ -n "$latest" ]; then
  # An annotated tag is followed by a ^{} line with the commit it points to.
  latest_commit="$(awk -v ref="refs/tags/$latest" \
    '$2 == ref || $2 == ref "^{}" { commit = $1 } END { print commit }' <<<"$remote_tags")"
  [ "$latest_commit" != "$head" ] || fail "$branch has no new commits since $latest"
fi

IFS=. read -r major minor patch <<<"${latest:-v0.0.0}"
major="${major#v}"
case "$bump" in
  major) tag="v$((major + 1)).0.0" ;;
  minor) tag="v$major.$((minor + 1)).0" ;;
  patch) tag="v$major.$minor.$((patch + 1))" ;;
esac

if git show-ref --verify --quiet "refs/tags/$tag"; then
  fail "$tag already exists locally but is not a release on $remote" \
    "If it is a leftover, delete it with: git tag -d $tag"
fi
git push --quiet --dry-run "$remote" "$head:refs/tags/$tag" ||
  fail "$remote does not accept a push of $tag; check your access rights"
ok "$tag is unused and can be pushed"

slug=
remote_url="$(git remote get-url "$remote")"
if [[ "${remote_url%.git}" =~ (^|[@/])github\.com[:/]([A-Za-z0-9._-]+/[A-Za-z0-9._-]+)$ ]]; then
  slug="${BASH_REMATCH[2]}"
fi

# Prints the value of a top-level string field of the newest CI run.
ci_field() {
  sed -nE "s/.*\"$1\": *\"([a-z_]+)\".*/\1/p" <<<"$ci_run" | head -n 1
}

ci_run=
if [ -n "$slug" ]; then
  # The token goes through stdin so that it does not show up in process lists.
  # Redirects are not followed, so it is only sent to the GitHub API.
  ci_run="$(printf '%s' "${GITHUB_TOKEN:+Authorization: Bearer $GITHUB_TOKEN}" |
    curl --fail --silent --show-error --proto '=https' --max-time 15 --header @- \
      "https://api.github.com/repos/$slug/actions/workflows/ci.yml/runs?head_sha=$head&branch=$branch&event=push&per_page=1" || true)"
fi
ci_status="$(ci_field status)"
ci_conclusion="$(ci_field conclusion)"
if [ -z "$ci_status" ]; then
  warn "CI status of ${head:0:7} is unavailable; check it on GitHub before continuing"
  [ -n "${GITHUB_TOKEN:-}" ] || warn "HTTP 403 or 429 means the anonymous API limit is used up; GITHUB_TOKEN avoids it"
elif [ "$ci_status" != completed ]; then
  fail "CI for ${head:0:7} has not finished yet (status: $ci_status)" \
    "Wait for it: https://github.com/$slug/actions"
elif [ "$ci_conclusion" != success ]; then
  fail "CI for ${head:0:7} did not succeed (result: ${ci_conclusion:-unknown})" \
    "See https://github.com/$slug/actions"
else
  ok "CI succeeded for ${head:0:7}"
fi

echo
if [ -n "$latest_commit" ] && git cat-file -e "$latest_commit^{commit}" 2>/dev/null; then
  echo "Commits since $latest:"
  git --no-pager log --no-merges --format='  %h %s' "$latest_commit..$head"
  echo
fi
printf 'Current version: %s\n' "${latest:-none}"
printf 'New version:     %s (%s)\n' "$tag" "$bump"
printf 'Commit:          %s\n\n' "$(git --no-pager log -1 --format='%h %s' "$head")"

if "$dry_run"; then
  echo "Dry run: no tag was created."
  exit 0
fi

printf 'Create and push %s? This publishes a release. [y/N] ' "$tag"
answer=
read -r answer || echo
case "$answer" in
  y | Y | yes | Yes | YES) ;;
  *)
    echo "Aborted; no tag was created."
    exit 1
    ;;
esac

# With an explicit message, tag.gpgSign signs the tag without opening an editor.
git tag --annotate --message "ssha $tag" "$tag" "$head" || fail "cannot create $tag"
if ! git push "$remote" "refs/tags/$tag"; then
  git tag --delete "$tag" >/dev/null
  fail "cannot push $tag; the local tag was removed again"
fi

echo
echo "Pushed $tag; the Release workflow is starting."
if [ -n "$slug" ]; then
  echo "  Progress: https://github.com/$slug/actions/workflows/release.yml"
  echo "  Release:  https://github.com/$slug/releases/tag/$tag (once finished)"
fi
