# Security

t-man is a local launchd service manager for macOS. It writes plists into
`~/Library/LaunchAgents` (or `/Library/LaunchDaemons` with `--daemon`) and
drives `launchctl`; it runs no daemon of its own. These count as security
issues: t-man touching a plist it does not manage, running a command other
than the one a caller asked for, or weakening a service's sandbox profile.
So does anything that sends local data off the machine.

## Reporting a vulnerability

Use GitHub's private vulnerability reporting: open the Security tab of this
repository and choose "Report a vulnerability". That keeps the details out of
the public issue list until a fix has shipped.

Include the output of `t-man version -o json` and steps to reproduce.

## What to expect

This is a one-person project. Reports get an acknowledgement within a week.
Fixes ship as a normal release, with a line in `CHANGELOG.md`.

## Supported versions

Only the latest release gets fixes. Releases are tagged `vX.Y.Z`.
