# Showing functions in the alias overview

## Status

Reviewed and implemented concept. In addition to the previously recognized alias
definitions, `ssha list` now also shows the function declarations described
here. This document records the scope, limits and acceptance criteria of the
implementation.

## Background

Alias files contain executable shell code and can define functions as well as
aliases, for example:

```bash
project-action() {
  case "$1" in
    status|start|stop)
      printf 'Requested action: %s\n' "$1"
      ;;
    *)
      printf 'Usage: project-action {status|start|stop}\n' >&2
      return 2
      ;;
  esac
}
```

Before this change, `ssha list <host>` only showed simple, single-line
`alias name=...` definitions. It does not execute the file. A function from a
selected remote alias file therefore remained invisible, even though it was
available in the interactive remote Bash.

## Goal

`ssha list` should show recognized function names in addition to aliases and
clearly separate the two kinds of definitions. It should remain a static
overview of the selected sources: no shell execution, no connection and no claim
to know the complete effective runtime state.

## Proposed scope

- `ssha list <host>` recognizes function declarations in all remote sources
  selected for that host: `ssha/shared`, `ssha/remote/common`, all matching
  pattern files and the exact host file.
- The complete overview follows the existing local and remote contexts. Without
  a selected host, it therefore only reads `local`, `shared` and
  `remote/common`; it reads neither exact host files nor pattern files.
- The text output groups recognized names by source in clearly separated
  **Aliases** and **Functions** sections. The Functions section shows the name
  and 1-based declaration line; the existing source header already gives the
  source path. The content of existing alias lines remains unchanged.
- `ssha list --json [host]` gains the fields `functions` and
  `function_overrides`. A function entry contains `name`, `context` and `source`
  with `path` and a 1-based `line`. Like an alias override, a function override
  contains `name`, `context`, ordered `definitions` and `winner`.
- `schema_version` remains `1`: both fields are additive extensions, and all
  existing fields keep their meaning and form. As with any extensible JSON
  schema, clients should tolerate unknown fields. Changing the schema version
  would not make existing fields more compatible and is reserved for a future
  incompatible change.
- Repeated function names are handled separately from alias overrides. An alias
  and a function with the same name are not definitions of the same category and
  do not create a cross-category override. Within each category, the last
  definition in the loading order of the same context wins.

## Recognition and limits

Complete shell analysis is not a goal. The initial scope supports the following
common Bash declaration headers:

- `name() {`
- `name () {`
- `function name {`
- `function name() {`

Spaces and tabs are allowed before or between the parts. The opening brace may
be on the next relevant line, with blank lines and comment lines in between. The
scanner only remembers one pending declaration header for this. It does not
track control structures or evaluate function bodies.

In the initial scope, function names use the same limited character syntax as
the existing static alias recognition: `A-Z`, `a-z`, `0-9`, `_` and `-`, with at
least one character. This also covers common names such as `project-action`. Bash
additionally accepts more unusual function names and Bash-specific dynamic
forms; these are not part of the promised scope.

The output contains only the recognized name and its location, not the function
header or body.

Shell syntax is dynamic: declarations can be conditional, compound, indirect or
loaded from other files. The initial scanner is line-based. It skips full-line
comments but can mistakenly recognize function-like lines in here-documents or
multiline strings, and miss unusual notation. It must demonstrate that inline
comments after a declaration header can be processed, but must not treat the
comment content as a declaration.

A listed function is therefore not necessarily defined in every session, and a
function that is not listed may still be available at runtime. The output and
documentation must make this limitation clear.

The list is not a security check. Alias files remain trusted shell code that is
executed when loaded. Listing function names must never execute that code.

## Decisions

- Only the declaration forms and name characters listed above are promised. The
  brace may move to the following relevant line.
- Function names use the same character class as statically recognized alias
  names. This is deliberately narrower than Bash, but deterministic and
  independent of a locally installed shell.
- Function definitions and function overrides have their own JSON fields. Their
  order and winners are only calculated within one `context`.
- The JSON schema version remains `1`; the exact extension is documented in
  `docs/website/reference/json.md`.
- The name and location are printed, not the source text of the body or
  declaration header.

## Implementation outline

1. Extend the internal scan of `aliasSource` so that each file contains separate
   alias and function definitions. File contents are still read exactly once;
   the existing source, context and load position remain unchanged.
2. Add a small line-based function scanner next to the alias regexp. It only
   returns `name` and the line of the declaration header, and has no access to
   execution functions or processes. No additional library is needed for this.
3. Apply the existing override calculation to both kinds of definitions without
   crossing category boundaries. The existing `overrides` remain exclusively
   alias overrides.
4. Add `Aliases` and `Functions` sections per source to the text output. The
   existing text blocks for host files remain unchanged. Where needed, a
   separate function override block follows the existing alias override block.
5. Extend the JSON model with `functions` and `function_overrides` arrays that
   are empty rather than `null`. As before, read errors must not produce partial
   output.
6. Update the CLI documentation and VitePress reference together:
   `docs/website/aliases.md` and `docs/website/reference/json.md`.

## Implemented tests

- Positive cases for `name() {`, `name () {`, `function name {`,
  `function name() {`, indentation, a brace on the following line, and blank
  lines/comments in between.
- Negative cases for full-line comments, function-like text in single-line
  strings, invalid or unsupported names, and incomplete declaration headers.
- Repeated function names across several sources, including matching pattern
  files; the last source wins per context.
- The same name used for an alias and a function creates two independent
  definitions and no cross-category overrides.
- A complete overview that does not read host files; host-specific output with
  the sources actually selected, in the existing loading order.
- A function body and other file contents create no process and no marker file
  during listing.
- JSON still contains schema `1`, deterministic empty arrays, path and line; on
  read errors, stdout remains empty.

## Acceptance criteria

- The example declaration `project-action() { ... }` is recognized as a function
  for the selected host and shown separately from aliases.
- Text and JSON output give the source path and 1-based line, and separate local
  and remote contexts as the existing behavior does.
- Tests cover supported declaration forms, repeated names, aliases and functions
  with the same spelling, and multiple sources.
- Negative tests demonstrate that the analysis executes neither file contents
  nor function bodies. Known limits of static recognition are documented.
- Existing alias output, override detection and JSON fields for aliases keep
  their previous meaning.
