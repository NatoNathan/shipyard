---
layout: home
title: Shipyard
titleTemplate: Release management for monorepos

hero:
  name: SEMVER · CHANGELOGS · RELEASES
  text: Plan your release in every pull request.
  tagline: Add a short note with each change. Shipyard calculates package versions, writes changelogs and tags your release.
  actions:
    - theme: brand
      text: Get started
      link: /guide/quick-start
    - theme: alt
      text: How it works
      link: /guide/concepts

features:
  - title: Changes reviewed like code
    details: Consignments are markdown files with YAML frontmatter, so reviewers see the version impact in the pull request diff.
    link: /guide/concepts#consignments
  - title: Dependency-aware bumps
    details: Linked packages follow dependency changes. Fixed packages keep their version until you record a change for them.
    link: /guide/monorepos
  - title: Prereleases and snapshots
    details: Promote builds from alpha to beta to release candidate, or create a timestamped snapshot for a pull request.
    link: /guide/prereleases
  - title: Your templates
    details: Format changelogs, tag names and commit messages with Go templates. Share defaults across repositories with external configuration.
    link: /configuration#extends
  - title: Custom metadata
    details: Capture ticket IDs and team names, validate them on entry and filter release notes by team.
    link: /guide/metadata
  - title: Verifiable releases
    details: Release archives and container images carry GitHub build provenance attestations you can check before you run them.
    link: /guide/installation#verify-a-release
---

## Install

::: code-group

```sh [brew]
brew install natonathan/tap/shipyard
```

```sh [npm]
npm install -g shipyard-cli
```

```sh [go]
go install github.com/natonathan/shipyard/cmd/shipyard@latest
```

```sh [docker]
docker run --rm -v "$PWD":/workspace -w /workspace ghcr.io/natonathan/shipyard:latest status
```

```sh [script]
curl -sSL https://raw.githubusercontent.com/natonathan/shipyard/main/install.sh | sh
```

:::

See [Installation](./guide/installation.md) for direct downloads, Windows and how to verify a release.

## Four commands, one release flow

| Step | Command | What it does |
| --- | --- | --- |
| 1 | [`shipyard add`](./reference/add.md) | Records the change as a consignment that ships in the same pull request. |
| 2 | [`shipyard status`](./reference/status.md) | Shows the pending bump for each package, including ones pulled in by dependencies. |
| 3 | [`shipyard version`](./reference/version.md) | Writes the new versions, updates changelogs, commits and tags. |
| 4 | [`shipyard release`](./reference/release.md) | Publishes a GitHub release for a tag that `version` created. |

## Supported ecosystems

Go, npm, Python, Helm, Cargo, Deno, Docker images, Terraform/OpenTofu modules, and anything else through regex-based custom version files. See [Ecosystems](./reference/ecosystems.md) for which files Shipyard reads and writes for each.

