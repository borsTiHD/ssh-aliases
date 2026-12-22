# CLI framework: concept for later

## Current state

For now, `ssha` keeps its own small argument dispatcher. Today, a framework such as `urfave/cli` would mainly add a dependency and integration work without simplifying the actual SSH or alias logic.

## When to reconsider

The question is worth revisiting if the CLI gains significantly more commands or options, or if generated help, shell completion and consistent argument validation bring real value. The single `--bootstrap` flag of `ssha-pages` still does not need a framework.

## Possible direction

If a framework is introduced, it should structure the user interface in `cmd/ssha`. `internal/ssha` remains responsible for SSH behavior, alias files, updates and their tests. `github.com/urfave/cli/v3` would be the candidate to evaluate for new development; the framework should not leak into the domain logic.

## Behavior that must be preserved

- An SSH target remains the normal positional call: `ssha <[user@]host>`.
- `list` and `init` remain reserved commands; `ssha -- list` and `ssha -- init` must still reach SSH targets with those names.
- Target validation, stdout/stderr output, update checks, signal handling and exit codes remain under the control of the existing app and process boundaries.
- Tests must still be able to check argument cases and the injectable input/output without a real SSH connection.

A framework should only be introduced once the expected benefit justifies this complexity and regression tests cover the CLI contracts listed above.
