# Prereleases and snapshots

Shipyard has two ways to publish a version before the stable release:

| | Stage prereleases | Snapshots |
| --- | --- | --- |
| Example version | `1.2.0-beta.3` | `1.2.0-snapshot.20261213-141100` |
| Command | `shipyard version prerelease` | `shipyard version snapshot` |
| Tracks state | Yes, in `.shipyard/prerelease.yml` | No |
| Good for | Release candidates people install | Builds of a branch or pull request |

In both cases the pending consignments stay where they are, and the changelog is only written at the stable release.

## Configure stages

```yaml
prerelease:
  stages:
    - name: alpha
      order: 1
      tagTemplate: "v{{.Version}}-alpha.{{.Counter}}"
    - name: beta
      order: 2
      tagTemplate: "v{{.Version}}-beta.{{.Counter}}"
    - name: rc
      order: 3
      tagTemplate: "v{{.Version}}-rc.{{.Counter}}"
  snapshotTagTemplate: "v{{.Version}}-snapshot.{{.Timestamp}}"
```

Stage names are yours to choose; `order` decides the sequence. In a monorepo, put `{{.Package}}` in each template so tags don't collide.

## A typical cycle

```sh
shipyard version prerelease   # 1.2.0-alpha.1 (starts at the lowest order)
shipyard version prerelease   # 1.2.0-alpha.2
shipyard version promote      # 1.2.0-beta.1
shipyard version promote      # 1.2.0-rc.1
shipyard version              # 1.2.0, writes the changelog, clears the consignments
```

`promote` refuses to go past the last stage. Run `shipyard version` to release the stable version. The target version is worked out from the pending consignments, so adding a `major` consignment during a beta moves the target too.

## Snapshots in CI

```sh
shipyard version snapshot --no-commit --no-tag --json
```

A snapshot never touches the prerelease state, so you can run it on any branch alongside stage prereleases.

## Exit codes

Both commands exit with `2` when there is nothing pending to release, or when `promote` can't advance. `promote` exits with `3` when no prerelease has been started. Scripts can treat `2` as "nothing to do".

Reference: [`prerelease`](../reference/prerelease.md), [`promote`](../reference/promote.md), [`snapshot`](../reference/snapshot.md).
