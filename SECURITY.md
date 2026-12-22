# Security policy

## Supported versions

Security fixes are only released in the latest stable release. Older versions
and prereleases do not receive fixes. Before reporting an issue, update to the
[latest version](https://borstihd.github.io/ssh-aliases/).

## Reporting a vulnerability

Please do **not** report vulnerabilities in public issues, pull requests or
discussions. Use GitHub's private reporting instead:
[Report a vulnerability](https://github.com/borsTiHD/ssh-aliases/security/advisories/new).

Helpful details include:

- the affected version (`ssha --version`) and platform,
- a description, the impact and any prerequisites,
- reproducible steps or a proof of concept without real hosts, credentials or
  personal data.

Reports are treated confidentially. A fix is published together with a security
advisory, which credits you if you wish.

## Scope

Alias files are deliberately trusted shell code and run on the target system.
The ability of your own alias files to run arbitrary commands is therefore not
a vulnerability. OpenSSH handles the connection, authentication and host-key
checks; please report vulnerabilities in those areas to the OpenSSH project.
