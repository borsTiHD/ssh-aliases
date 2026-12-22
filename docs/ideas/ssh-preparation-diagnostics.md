# Grouping SSH diagnostics from preparation

## Status

Non-binding idea for a future implementation. The existing connection lifecycle
and direct output remain unchanged for now.

## Background

`ssha` starts SSH for the alias upload and then again for the interactive remote
session. A configured proxy can start additional SSH processes. The same
warnings can therefore appear several times, for example the post-quantum
warning of newer OpenSSH clients. That warning comes from the client and
concerns the negotiated key exchange, not just the OpenSSL version or a MOTD
printed by the server.

The upload already uses `LogLevel=ERROR`; messages suppressed by it cannot be
collected afterwards. A proxy process does not automatically inherit the options
of the outer SSH call. The exact number and origin of messages therefore depend
on the SSH/proxy configuration.
See [Connection lifecycle](../website/connection.md).

## Goal

Present diagnostics from technical helper connections more clearly, without
permanently disabling warnings or disrupting authentication. The presentation
should depend as little as possible on specific OpenSSH warning texts.
Identical messages could be grouped with a repetition count before `ssha` starts
the interactive connection.

## Possible approaches

1. **Direct output with clearly separated phases:** Make the existing status
   lines easier to understand where needed. This is the lowest-risk approach but
   does not reduce repetitions.
2. **Optionally buffered preparation:** Collect diagnostics from the upload
   process in memory and print them as preparation diagnostics after it ends,
   before the interactive connection. On failure, the diagnostics appear before
   the final error message. Only group repetitions if a reliable unit can be
   defined for them.

Example of a possible grouped mode:

```text
ssha: SSH diagnostics from preparation:
<unchanged message block>
ssha: Identical message received 2 times in total.
ssha: [3/3] Opening interactive SSH session...
```

Both approaches leave the interactive connection unfiltered. It can print the
same warning again. A guarantee of "only once per ssha call" is therefore not
part of this limited proposal.

## Limits and risks

- stderr does not contain structured warning objects. Line breaks do not
  reliably delimit multiline messages; removing individual lines can distort
  text. Proxy output can also be interleaved.
- Identical text can refer to different connections. A repetition count
  preserves that hint but does not attribute it to a jump host or target server.
  Do not guess the host from the text.
- stderr can contain MFA instructions and other time-critical information.
  Buffering can hide necessary information while the process waits for input.
  Prompts without a trailing newline must also be considered.
- Ordinary OpenSSH can already handle password, key passphrase and
  keyboard-interactive prompts through the local terminal, even though stdin
  carries alias data during the upload. `-T` only disables the remote
  pseudo-terminal. However, this guarantees nothing for arbitrary proxy programs
  that use their own input/output channels or stdin for user input.
- A stderr collector does not automatically capture messages written directly to
  the terminal. It therefore cannot guarantee complete collection from all
  programs involved.

## Steps before an implementation

1. Examine the output channels with direct SSH, ProxyJump and a custom
   ProxyCommand. Include passwords, key passphrases, MFA and host-key
   confirmation.
2. Use a small prototype to check whether generic buffering remains safe to use
   with the supported authentication methods at all. Without that evidence, keep
   direct output; do not present heuristic detection of security-relevant
   prompts as a guarantee.
3. Define the message unit and comparison rule. Do not normalize text to make
   different diagnostics artificially equal. When in doubt, print output
   unchanged rather than deduplicating it.
4. Decide whether the benefit justifies an explicitly enabled buffered mode. Do
   not promise new flags or configuration formats in advance.
5. Decide whether this mode keeps `LogLevel=ERROR`. A change would reveal
   diagnostics and banners that were previously hidden and must be documented as
   a deliberate behavior change.

## Acceptance criteria for a future implementation

- The default mode remains unchanged; the interactive session is neither
  buffered nor filtered by warning text.
- Tests with fake SSH and controlled proxy processes check ordering, identical
  and different multiline diagnostics, fragmented writes, and output without a
  trailing newline.
- Suppressed repetitions have a correct count. Output that cannot be attributed
  reliably is preserved; stdout is neither interpreted as diagnostics nor
  deduplicated.
- Terminal-based tests check passwords, MFA, host-key confirmation and key
  passphrases. Information shown before required input must not stay hidden until
  the process ends. Unsupported setups must be described explicitly.
- Diagnostics already collected are not lost on upload failure, cancellation or
  a signal. Exit status, signal forwarding and remote cleanup are preserved;
  there are no additional connection attempts.
- Collection uses a fixed memory limit and no persistent diagnostic files. When
  the limit is reached, switch completely and visibly to direct output without
  discarding data or counting output twice. Passwords and MFA responses are not
  recorded.
- The connection documentation explains limits, activation and possible
  repetitions when the interactive connection is opened afterwards.
