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
| `versionFiles` | No | `[tag-only]` reads the version from git tags and writes no files |
| `extraFiles` | No | Extra files to rewrite with the version (any ecosystem, write-only) |
| `initialVersion` | No | Version used by tag-based packages before their first tag (default `0.0.0`) |
| `docker` | No | Docker settings (ecosystem `docker` only) |
| `custom` | No | Custom settings (ecosystem `custom` only) |
| `dependencies` | No | Other packages this depends on |
| `templates` | No | Package-specific template overrides |

#### Ecosystems

| Value | Version File | Description |
|-------|--------------|-------------|
| `go` | `version.go` or a `// version:` comment in `go.mod` | Go modules (or tag-only) |
| `npm` | `package.json` | Node.js packages |
| `python` | `__init__.py` or `setup.py` | Python packages |
| `helm` | `Chart.yaml` | Helm charts |
| `cargo` | `Cargo.toml` | Rust crates |
| `deno` | `deno.json` | Deno modules |
| `docker` | `Dockerfile` / `Containerfile` | Container images (file or git tags) |
| `terraform` | none (git tags) | Terraform modules; `opentofu` is an alias |
| `custom` | regex-located files | Anything else (file or git tags) |

#### Tag-Only Mode

Any ecosystem can read its version from git tags instead of files:

```yaml
packages:
  - name: my-lib
    path: ./
    ecosystem: go
    versionFiles:
      - tag-only
```

The current version is the highest tag that matches the package's tag template
(`tagName`). Shipyard renders the template with a placeholder version and keeps
the text around it, so `{{ .Package }}/v{{ .Version }}` matches `my-lib/v1.2.3`.

- If a version file still exists and disagrees with the latest tag, the command fails
  and shows both, rather than silently picking one.
- With no matching tag yet, an existing version file is used, else `initialVersion`.
- In a repo with more than one package, two packages can't share a tag pattern:
  the shared `builtin:default` (`v{{ .Version }}`) is refused for tag-based packages.
  Give them a per-package `tagName`.
- CI checkouts must fetch tags (`actions/checkout` with `fetch-depth: 0`), or every
  tag-based package reads as `initialVersion`.

#### Docker

```yaml
packages:
  - name: api-image
    path: services/api
    ecosystem: docker
    docker:
      dockerfile: Dockerfile     # default; falls back to Containerfile
      versionArg: VERSION        # rewrite ARG VERSION=1.2.3 (default: don't touch ARGs)
      ociLabel: true             # org.opencontainers.image.version; omit = update if present
      imageTags: ["{{ .Version }}", "{{ .Major }}.{{ .Minor }}", "{{ .Major }}", "latest"]
    templates:
      tagName:
        inline: "{{ .Package }}/v{{ .Version }}"
```

The version is read from every configured location in the Dockerfile (they must
agree); only literal versions count, so `LABEL ...version=$VERSION` is ignored.
If the Dockerfile holds no version, the image is tag-only. Shipyard never builds
or pushes images: `shipyard tags api-image --image ghcr.io/acme/api` prints the
tags for your build step. Prereleases only get their full version tag, and `+`
build metadata becomes `-` because image tags can't contain `+`.

#### Terraform / OpenTofu

```yaml
packages:
  - name: vpc
    path: modules/vpc
    ecosystem: terraform   # or opentofu
    templates:
      tagName:
        inline: "vpc-v{{ .Version }}"
```

Modules have no version file; registries read git tags, so this ecosystem is
always tag-based. The public Terraform and OpenTofu registries need one module per
repository with `vX.Y.Z` tags. HCP Terraform / Terraform Enterprise support
monorepo modules with a tag prefix such as `vpc-`, matching the template above.

#### Custom

```yaml
packages:
  - name: android
    path: apps/android
    ecosystem: custom
    custom:
      files:
        - path: VERSION                    # no pattern: whole file, trimmed
        - path: app/build.gradle.kts
          pattern: 'versionName = "(?P<version>[^"]+)"'
        - path: app/build.gradle.kts
          pattern: 'versionCode = (?P<version>\d+)'
          format: '{{ .Major }}{{ printf "%02d%02d" .Minor .Patch }}'
```

- `pattern` is a Go (RE2) regex with a named group `version`, checked at load time.
- Files without `format` are read and must all agree. Files with `format` are write-only;
  `format` templates get `.Version`, `.Major`, `.Minor`, `.Patch`, `.Prerelease`, `.Build`.
- A pattern must match exactly once unless `replace: all` is set; zero matches is an error.
- Paths are relative to the package, must stay inside the repository, and can't be symlinks.
- With no `files`, the version comes from git tags.

#### Extra Files

Any package can rewrite more files with its own version. The ecosystem's own file
stays the source of truth; extra files are write-only:

```yaml
packages:
  - name: api
    path: services/api
    ecosystem: npm
    extraFiles:
      - path: openapi.yaml
        pattern: '(?m)^  version: (?P<version>\S+)$'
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

#### Git template sources

`git:<repo>#<path>@<ref>` reads one file from a git repository:

- `<repo>` is an `https://` or `ssh` URL, or a scheme-less host such as `github.com/org/repo` (read as `https://github.com/org/repo`).
- `<ref>` is a branch, a tag, a full 40-character commit hash, or a full `refs/...` name. It defaults to `main`.
  When a name is both a branch and a tag, the branch wins; use `refs/tags/<name>` to force the tag.
- A commit hash pins the template to exact content. Shipyard first asks the server for that commit directly; servers that refuse
  (many do) fall back to cloning the repository and checking the commit out, which only works when the commit is reachable from a
  branch or tag.

```yaml
templates:
  changelog:
    source: git:github.com/org/templates#changelog.tmpl@v1.2.0
  tagName:
    source: git:github.com/org/templates#tag.tmpl@0123456789abcdef0123456789abcdef01234567
```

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

Remote template downloads are bounded: URL sources use a timeout, response-size limit, and redirect limit; git sources are shallow-cloned with the loader timeout and only read normalized paths inside the clone. Remote templates must use `https://`: a plain `http://` template URL (or a `git:http://...` or `git:git://...` clone URL) is refused with an error, and so is a redirect that downgrades to `http://`, because anyone on the network path could otherwise alter text that ends up in changelogs, tag names and commit messages. Authentication is explicit via the configured template auth token and is not inferred from process environment by the template itself; Shipyard also refuses to send that token to a different origin on redirect. `ssh` and `https` git URLs are unaffected.

#### Builtin Templates

| Template | Builtins Available |
|----------|-------------------|
| `changelog` | `builtin:default`, `builtin:keepachangelog` |
| `tagName` | `builtin:default` (`v1.2.3`), `builtin:go` (`pkg/v1.2.3`), `builtin:npm` (`pkg@1.2.3`), `builtin:go-annotated`, `builtin:detailed-annotated` |
| `releaseNotes` | `builtin:default`, `builtin:grouped` |
| `commitMessage` | `builtin:default`, `builtin:detailed` |

### `metadata`

Define custom metadata fields for consignments. For how metadata reaches templates and release-notes filters, and worked examples, see [Custom metadata](./guide/metadata.md).

```yaml
metadata:
  fields:
    - name: issue
      required: true
      pattern: "^[A-Z]+-[0-9]+$"
    - name: team
      allowedValues: [platform, web, data]
```

#### Field Properties

| Property | Description |
|----------|-------------|
| `name` | Field name (used in `--metadata key=value` and as `.Metadata.<name>` in templates; names with `-` need `index .Metadata "<name>"`). Case-sensitive. |
| `required` | `shipyard add` fails if the field is missing or empty |
| `type` | `string` (default), `int`, `list`, or `map` |
| `default` | Written to the consignment when the field is left out, then validated (from v0.8.1; earlier versions didn't write it) |
| `description` | Help text for interactive prompts |
| `allowedValues` | List of valid values (string fields); interactive `add` shows a picker |

#### String Validation

| Property | Description |
|----------|-------------|
| `pattern` | Go regular expression. Not anchored: use `^...$` to match the whole value |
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

`map` fields take a JSON object and have no further validation.

#### Validation Behaviour

- Only `shipyard add` validates metadata. Hand-written consignments and `shipyard validate` are not checked against these fields.
- Keys that are not defined here are still accepted and stored as strings.
- Values are stored with their type (`risk: 3`, a YAML list for `list`, a YAML mapping for `map`).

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