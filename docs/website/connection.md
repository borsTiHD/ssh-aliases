# Connection lifecycle

## Progress messages

Connection steps are announced on stderr:

```text
ssha: [1/3] Preparing local aliases...
ssha: [2/3] Preparing remote cache and uploading aliases (SSH connection)...
ssha: [3/3] Opening interactive SSH session...
```

If an actual update request runs first:

```text
ssha: Checking for updates...
```

Cached results and unversioned builds do not show that request step.
These messages announce a starting phase, not a successful completion or
a percentage. There are no animations or cursor controls.
OpenSSH password prompts, host-key questions and errors remain usable.
Messages also appear when stderr is redirected. Once the interactive
SSH process starts, `ssha` prints no more progress messages.

## Two SSH connections

1. Validate the target and selected sources and assemble alias data in
   memory. No local session file is written.
2. Use `ssh -T -o LogLevel=ERROR` to prepare the private remote cache,
   remove old leftovers and upload through stdin into a unique file with
   mode `0600`. `-T` prevents a pseudo-terminal, including when your config
   has `RequestTTY force`. A byte-count mismatch fails and removes the file.
3. Use `ssh -t` to start `bash --rcfile ... -i`. OpenSSH receives stdin,
   stdout and stderr directly. The rcfile loads the remote `~/.bashrc`,
   then [selected aliases](./aliases.md#loading-order).
4. Preserve the session's exit status while a remote trap removes any
   remaining session file.

The rcfile deletes itself in its first line. Bash reads the entire rcfile
before executing its commands, so the file is no longer needed and is
already absent during the session. No permanent remote hook or binary is
installed.

OpenSSH reads password and host-key prompts from the terminal, not the
upload's stdin. Remote startup commands reading stdin can consume upload
data; see [upload failures](./troubleshooting.md#upload-fails).

The two connections can require two authentications.
Optional [multiplexing](./ssh-configuration.md#multiplexing) can reuse one.

## Remote cache and cleanup

The cache is `~/.cache/ssh-aliases`, owned by your remote user, with mode
`0700`. It must not be a symlink.
Session names begin with `ssha-v1-` and are unique per connection.

On preparation, old regular files owned by your user matching
`ssha-v1-*.aliases` are removed using `find -mtime +1`.
That means rounded day intervals: **earliest after 48 hours**, not exactly
after 24 hours. Old empty `ssha-v1-*.aliases.active` lock directories from
previous versions are also cleaned. Unrelated names are left alone.
Current sessions need no lock because their file deletes itself.

Required preparation failures stop the connection. Only age-based
cleanup is best effort, with a visible warning on failure.
There is no automatic extra SSH connection after a connection error.

An interrupted or incomplete upload removes the partial file.
A hard kill or crash between completed upload and Bash startup may leave a
file until the next age cleanup. After Bash has started reading its rcfile,
the file is already deleted. There are no local session leftovers.

## Exit status and signals

- Normal output uses stdout; warnings and errors use stderr.
- Local errors return 1. SSH failures retain their status, for example
  255 for connection failure or 1 for incomplete upload.
- Interactive session status is passed through without an extra `ssha`
  error. This can include a failed last command before logout.
- HUP, INT and TERM are forwarded to the active OpenSSH process. If it
  does not react, it is killed after two seconds.
- Signals are represented as `128 + signal number`.
- In an interactive session, OpenSSH manages the terminal; Ctrl-C is
  normally handled remotely.

The cleanup trap preserves the primary process status.
