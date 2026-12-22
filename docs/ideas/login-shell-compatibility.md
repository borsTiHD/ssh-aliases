# Login shell compatibility: concept

## Status

Non-binding idea. Starting an interactive remote Bash that is not a login shell
remains the default.

## Background

The connection starts with `bash --rcfile ... -i`. The remote Bash is therefore
interactive but not a login shell. Output from the authentication banner and
MOTD can differ from `ssh <host>`. In particular, later output from login
profiles or Ansible hooks may be missing. The
[user documentation](../website/troubleshooting.md#banner-or-motd-differs-from-ordinary-ssh)
describes this difference.

## Possible direction

An optional login compatibility mode could additionally take the server's normal
Bash login initialization into account. It should initially be limited to Bash
and must not replace the existing mode. A possible flag such as `--login-shell`
is only a working title; before implementation, a small prototype must
establish which Bash invocation actually provides the desired initialization.

What matters is not only that startup files run, but that `ssha` makes their
output visible in the same interactive terminal and then loads the alias file
in the expected order.

## Open technical questions

- Login profiles often source `~/.bashrc` themselves. The existing alias file
  also includes it. A new variant must not accidentally run it twice.
- Profile scripts can have side effects, abort or ask additional questions. In
  login mode, this behavior depends on the server, as with ordinary SSH.
- Delayed background output must remain visible, without `ssha` artificially
  reprinting MOTD text or ending the interactive process early.
- Signal forwarding, exit status and remote cleanup must be preserved even if
  login profiles return errors or replace the shell.
- The server may have a different login shell configured. Before implementation,
  decide whether this feature should explicitly use Bash login profiles or the
  configured shell.

## Proposed scope

- The existing non-login mode remains the unchanged default.
- Login compatibility is enabled explicitly per call; remote profiles are not
  changed and nothing is permanently installed on the server.
- No automatic detection or recreation of MOTD output.
- Only consider later configuration in `~/.ssh/config` if the per-call flag
  proves insufficient in practice.

## Acceptance criteria for a future implementation

- Fake SSH tests cover arguments, alias file order and the unchanged default
  mode.
- An authorized test host is used to check the login profile, `.bashrc`, delayed
  Ansible output, host-key/password prompts, Ctrl-C and a normal `exit`.
- Profile contents are not interpreted locally and remote profiles are not
  changed.
- An error in login mode preserves the defined exit status and cleans up the
  session file on a best-effort basis. In login mode, too, the file must delete
  itself once it has been read completely (see
  [connection lifecycle](../website/connection.md#two-ssh-connections)).
- The documentation explains that login profiles run additional commands and
  side effects.
