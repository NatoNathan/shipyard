# Security Policy

## Supported versions

Shipyard is pre-1.0 and only the latest release gets security fixes. If you are on an
older version, upgrade first (`shipyard upgrade`, or reinstall from the
[releases page](https://github.com/NatoNathan/shipyard/releases/latest)) and check
whether the problem is still there.

| Version        | Supported |
| -------------- | --------- |
| Latest release | Yes       |
| Anything older | No        |

## Reporting a vulnerability

**Do not open a public issue, discussion or pull request for a security problem.**

Report it privately through GitHub:
[Report a vulnerability](https://github.com/NatoNathan/shipyard/security/advisories/new)
(also under the repository's **Security** tab). Only the maintainer can see the report.

A useful report includes:

- The Shipyard version (`shipyard --version`) and how it was installed (release
  archive, `install.sh`, Homebrew, npm, Docker image, GitHub Action, `go install`)
- What an attacker can do, and what they need to control to do it (a config file, a
  consignment, a template, a remote config URL, a pull request, a git tag, ...)
- Steps or a minimal repository that reproduce it
- Any fix or mitigation you have in mind

## What to expect

Shipyard is maintained by one person in their spare time, so these are targets and not
guarantees:

- An acknowledgement within 7 days
- An assessment (accepted, needs more information, or not a vulnerability) within 14 days
- For accepted reports, a fix in a new release, a published GitHub security advisory,
  and credit to you in it unless you would rather not be named

Please give a fix a reasonable chance to ship before you publish details. If you have
heard nothing after 14 days, a public issue that says only "please check the private
security reports" is fine.

There is no bug bounty.

## Scope

In scope:

- The `shipyard` CLI and the code in this repository
- The GitHub Action (`action.yml`) and `install.sh`
- The release pipeline and what it publishes: release archives, the npm package, and
  the Docker images on GHCR
- The self-upgrade command

Things that are generally not vulnerabilities here:

- Shipyard doing what the repository's own configuration tells it to. Config and templates
  are trusted input from whoever controls the repository, in the same way a
  `Makefile` is.
- Vulnerabilities in a dependency that Shipyard's use of it cannot reach. Report those
  upstream. If you can show that Shipyard is affected, that is in scope.
- The documentation site's development server and other tooling that is not shipped
  in a release.

If you are not sure whether something counts, report it privately anyway.

## Verifying releases

Release archives and Docker images from v0.7.4 onwards carry GitHub build provenance
attestations, which prove they were built by this repository's release workflow from
the tagged commit. See
[Verifying a download](README.md#installation) in the README for the
`gh attestation verify` commands.
