---
layout: home
title: Shipyard
titleTemplate: Release management for monorepos

hero:
  name: SEMVER · CHANGELOGS · RELEASES
  text: Release management that lives in your pull requests.
  tagline: Write a consignment with each change. Shipyard works out the next version for every package in your repo, follows the dependency graph, writes the changelog and tags the release.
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
  - title: Dependency-aware bumps
    details: Linked and fixed strategies carry bumps through the package graph, and cycles are grouped so their packages move together.
  - title: Prereleases and snapshots
    details: Cut alpha, beta and rc builds, promote them through stages, or stamp a timestamped snapshot for a CI build.
  - title: Your templates
    details: Changelogs, tag names and commit messages are Go templates with Sprig functions, built in or your own.
  - title: Built for CI
    details: Every command takes --json and --quiet, and Shipyard ships as a binary, an npm package and a container image.
  - title: Verifiable releases
    details: Release archives and container images carry GitHub build provenance attestations you can check before you run them.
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

