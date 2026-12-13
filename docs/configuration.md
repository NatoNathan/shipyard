# Configuration Reference

The `shipyard.yaml` file defines how Shipyard manages versioning for your repository.

**Location**: `.shipyard/shipyard.yaml`

## Full Example

```yaml
extends:
  - url: https://example.com/shared-config.yaml

packages:
  - name: my-api
    path: packages/api
    ecosystem: npm
    templates:
      changelog:
        source: builtin:keepachangelog   # not used yet, see "What each template is used for"
      tagName:
        source: builtin:npm
    dependencies:
      - package: shared-types
        strategy: linked

  - name: shared-types
    path: packages/types
    ecosystem: npm

templates:
  changelog:
    source: builtin:default
  tagName:
    inline: "{{ .Package }}/v{{ .Version }}"   # per-package tags; see below
  releaseNotes:
    source: builtin:default
  commitMessage:
    source: builtin:default

metadata:
  fields:
    - name: author
      required: true
      type: string
      pattern: "^[a-z]+@example\\.com$"
    - name: issue
      type: string
      allowedValues: []
    - name: priority
      type: string
      allowedValues: [low, medium, high]
      default: medium

consignments:
  path: .shipyard/consignments

history:
  path: .shipyard/history.json

github:
  owner: myorg
  repo: myrepo
```

## Top-Level Fields

### `extends`

> **Not implemented yet.** Shipyard parses `extends` (and `shipyard init --remote` writes it) but
> never fetches or merges the remote config: the local file is used as-is. String entries such as
> `- "https://..."` also fail to load; only the object form below parses. Until this lands, copy
> shared settings into each repository.

Extend from remote configuration sources.

```yaml
extends:
  - url: https://example.com/config.yaml
  - git: github.com/org/repo
    path: .shipyard/shared.yaml
    ref: main
```

| Field | Description |
|-------|-------------|
| `url` | HTTP(S) URL to fetch config from |
| `git` | Git repository to clone |
| `path` | Path within git repo (default: `.shipyard/shipyard.yaml`) |
| `ref` | Git ref to checkout (branch, tag, commit) |

### `packages`

List of versionable packages in the repository.

A package `path` must be relative and stay inside the repository: absolute paths and paths that
climb out with `..` are rejected when the config loads, because Shipyard writes version files and
changelogs under it.

```yaml
packages:
  - name: my-package
    path: ./
    ecosystem: go
```

| Field | Required | Description |
|-------|----------|-------------|
| `name` | Yes | Unique package identifier |
| `path` | Yes | Path to package root (relative to repo root) |
| `ecosystem` | No | Package ecosystem (auto-detected if omitted) |
| `versionFiles` | No | Files to update with version (auto-detected) |
| `dependencies` | No | Other packages this depends on |
| `templates` | No | Package-specific template overrides |

#### Ecosystems

| Value | Version File | Description |
|-------|--------------|-------------|
| `go` | `VERSION` file | Go modules (or tag-only) |
| `npm` | `package.json` | Node.js packages |
| `python` | `__init__.py` or `setup.py` | Python packages |
| `helm` | `Chart.yaml` | Helm charts |
| `cargo` | `Cargo.toml` | Rust crates |
| `deno` | `deno.json` | Deno modules |

#### Tag-Only Mode

For packages that don't need version files updated (e.g., Go modules):

```yaml
packages:
  - name: my-lib
    path: ./
    ecosystem: go
    versionFiles:
      - tag-only
```

#### Dependencies

```yaml
dependencies:
  - package: shared-types
    strategy: linked
    bumpMapping:
      major: major
      minor: minor
      patch: patch
```

| Field | Description |
|-------|-------------|
| `package` | Name of the dependency package |
| `strategy` | `linked` (default: this package gets the same bump as the dependency, or the `bumpMapping` result) or `fixed` (no automatic bump; update this package yourself) |
| `bumpMapping` | Custom mapping of dependency bumps to this package |

### `templates`

Global template configuration. Package-level templates override these.

```yaml
templates:
  changelog:
    source: builtin:default
  tagName:
    source: builtin:go
  releaseNotes:
    inline: |
      # {{.Package}} {{.Version}}
      {{range .Consignments}}- {{.Summary}}
      {{end}}
  commitMessage:
    source: .shipyard/templates/commit.tmpl
```

Each template accepts either:
- `source`: Path to `.tmpl` file, builtin name, HTTP(S) URL, or git source (`git:<repo>#<path>@<ref>`)
- `inline`: Template content directly in YAML

Each template must be a map. A bare string such as `tagName: "v{{.Version}}"` fails to load with
`expected a map or struct, got "string"`.

#### What each template is used for

Not every template is wired into every command yet:

| Template | Used by | Package-level override |
|----------|---------|------------------------|
| `tagName` | `version` (package tags). Pre-release and snapshot tags use `prerelease.stages[].tagTemplate` and `prerelease.snapshotTagTemplate` | Yes |
| `changelog` | `version` (regenerates each package's `CHANGELOG.md`). Only `source` is read; `inline` is ignored | No, the global one is used |
| `commitMessage` | `version` commit message. Only `source` is read; `inline` is ignored | No |
| `releaseNotes` | Not read by any command yet. `release` and `release-notes` use the built-in release notes template; `release-notes --template` picks another builtin or file | No |

#### Remote Template Trust Boundaries

Treat remote templates as code from the repository or server that provided them. Shipyard renders templates in-process, but the default function map blocks environment and DNS access: Sprig's `env`, `expandenv`, and `getHostByName` functions are unavailable unless environment access is explicitly enabled by trusted application code.

Remote template downloads are bounded: HTTP(S) sources use a timeout, response-size limit, and redirect limit; git sources are shallow-cloned with the loader timeout and only read normalized paths inside the clone. Authentication is explicit via the configured template auth token and is not inferred from process environment by the template itself. Shipyard refuses to send that token to a non-`https://` URL.

#### Builtin Templates

| Template | Builtins Available |
|----------|-------------------|
| `changelog` | `builtin:default`, `builtin:keepachangelog` |
| `tagName` | `builtin:default` (`v1.2.3`), `builtin:go` (`pkg/v1.2.3`), `builtin:npm` (`pkg@1.2.3`), `builtin:go-annotated`, `builtin:detailed-annotated` |
| `releaseNotes` | `builtin:default`, `builtin:grouped` |
| `commitMessage` | `builtin:default`, `builtin:detailed` |

### `metadata`

Define custom metadata fields for consignments.

```yaml
metadata:
  fields:
    - name: author
      required: true
      type: string
    - name: priority
      type: string
      allowedValues: [low, medium, high]
      default: medium
```

#### Field Properties

| Property | Description |
|----------|-------------|
| `name` | Field name (used in `--metadata key=value`) |
| `required` | Whether field must be provided |
| `type` | `string`, `int`, `list`, or `map` |
| `default` | Default value if not provided |
| `description` | Help text for interactive prompts |
| `allowedValues` | List of valid values |

#### String Validation

| Property | Description |
|----------|-------------|
| `pattern` | Regex pattern to match |
| `minLength` | Minimum string length |
| `maxLength` | Maximum string length |

#### Integer Validation

| Property | Description |
|----------|-------------|
| `min` | Minimum value |
| `max` | Maximum value |

#### List Validation

| Property | Description |
|----------|-------------|
| `itemType` | Type of list items (`string` or `int`) |
| `minItems` | Minimum number of items |
| `maxItems` | Maximum number of items |

### `consignments`

Configure consignment storage.

```yaml
consignments:
  path: .shipyard/consignments
```

| Field | Default | Description |
|-------|---------|-------------|
| `path` | `.shipyard/consignments` | Directory for pending consignments |

### `history`

Configure version history storage.

```yaml
history:
  path: .shipyard/history.json
```

| Field | Default | Description |
|-------|---------|-------------|
| `path` | `.shipyard/history.json` | Path to history file |

### `github`

GitHub integration settings for the `release` command.

```yaml
github:
  owner: myorg
  repo: myrepo
```

| Field | Description |
|-------|-------------|
| `owner` | GitHub organization or username |
| `repo` | Repository name |

**Note**: The `GITHUB_TOKEN` environment variable must be set for GitHub operations.

## Minimal Configuration

For a single-package repository:

```yaml
packages:
  - name: my-app
    path: ./
    ecosystem: npm
```

Everything else uses sensible defaults.

## See Also

- [`init`](./reference/init.md) - Generate configuration interactively
- [Consignment Format](./consignment-format.md) - Consignment file structure
- [Tag Generation Guide](./tag-generation.md) - Template customization