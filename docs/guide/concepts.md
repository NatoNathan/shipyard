# Core concepts

## Packages

A package is anything with its own version: a Go module, an npm package, a Helm chart, a Rust crate. Each package has a `name`, a `path` and an `ecosystem` in `.shipyard/shipyard.yaml`. The ecosystem tells Shipyard which file holds the version. See [Ecosystems](../reference/ecosystems.md).

## Consignments

A consignment is a markdown file in `.shipyard/consignments/` describing one change:

```markdown
---
id: 20261213-141100-k3x9qa
timestamp: "2026-12-13T14:11:00Z"
packages:
  - api
changeType: minor
---

Add batch endpoint
```

The `changeType` is `patch`, `minor` or `major`. When several consignments touch one package, the largest change type wins. You can require extra fields such as an issue number with [metadata](../configuration.md#metadata). Full schema: [Consignment format](../consignment-format.md).

## Versioning

[`shipyard version`](../reference/version.md) does the release in one step:

1. Reads pending consignments and works out each package's bump.
2. Applies dependency propagation (below).
3. Writes new versions to each package's version files.
4. Appends the consignments, with their new versions, to the history file and deletes them from the consignments directory.
5. Regenerates changelogs from the full history.
6. Commits and creates one git tag per package.

Use `--preview` to see the result without changing anything.

## History

`.shipyard/history.json` is the record of every released consignment and the version it went out in. Changelogs and release notes are rendered from it, so you can change a changelog template and regenerate every past entry.

## Dependencies and propagation

In a monorepo a package can declare the packages it depends on:

```yaml
packages:
  - name: core
    path: packages/core
  - name: api
    path: packages/api
    dependencies:
      - package: core
        strategy: linked
```

| Strategy | When `core` is bumped |
| --- | --- |
| `linked` | `api` is bumped too, with the same change type, or as set by `bumpMapping` |
| `fixed` | `api` is not bumped automatically |

Shipyard builds a dependency graph, finds cycles, and applies bumps in dependency order. Packages that depend on each other in a cycle are bumped together. More in [Monorepos](./monorepos.md).

## Templates

Changelogs, tag names and commit messages are Go templates with [Sprig](https://masterminds.github.io/sprig/) functions. Each template is a map with either `source` (a builtin such as `builtin:default`, a file path or a URL) or `inline` text:

```yaml
templates:
  tagName:
    inline: "v{{ .Version }}"
```

A plain string such as `tagName: "v{{ .Version }}"` is not accepted. See [Tag templates](../tag-generation.md) and [Configuration](../configuration.md#templates).
