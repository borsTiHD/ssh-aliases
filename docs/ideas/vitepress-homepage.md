# VitePress as the home page: concept

## Background

GitHub Pages publishes two interfaces side by side: the lightweight download
home page at `/` (from `cmd/ssha-pages/index.html`) and the VitePress
documentation at `/docs/` (see
[Development and releases](../development-releases.md)). All explanations and
installation help are already in VitePress; the download page is only a parallel
entry point. Release selection, checksums, manifest and installer are
independent of the frontend and come from the same Go command generators.

## When to reconsider

- The content of the download page and the documentation drifts apart, or
  maintaining both takes noticeable effort.
- The documentation home page should become the only entry point for users.

## Possible direction

1. Move the VitePress home page to `/` and adjust `base` and all links.
2. Preserve existing `/docs/` links with tested redirects or compatibility
   pages.
3. Only replace the download home page once accessibility, architecture
   selection, installation instructions and usability without JavaScript have
   been accepted in VitePress.
4. Keep `/version.json`, `/install.sh` and `/downloads/` unchanged, because
   installed binaries and copied commands use these addresses.

## Open questions

- Are static redirect pages on GitHub Pages sufficient, or are permanent
  compatibility pages needed under `/docs/`?

## Acceptance criteria for a future implementation

- `/` shows the VitePress home page with both architecture downloads and all
  installation methods, including without JavaScript.
- Old `/docs/` addresses lead to the matching content without an error page.
- `version.json`, `install.sh` and `downloads/` keep their addresses and
  content; `cmd/ssha-pages` checks origin and checksums as before.
