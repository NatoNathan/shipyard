# Configuration Reference

The `shipyard.yaml` file defines how Shipyard manages versioning for your repository.

**Location**: `.shipyard/shipyard.yaml`

## Full Example

```yaml
extends:
  - url: https://example.com/shared-config.yaml   # see "extends" below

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

Extend from remote configuration sources: an organisation's shared templates, metadata fields or
pre-release stages, kept in one place. Each entry is fetched, validated and merged beneath your local
config, so the local file always has the last word.

```yaml
extends:
  - https://example.com/shared-config.yaml            # string form: a URL
  - github.com/org/repo#.shipyard/shared.yaml@v2      # string form: git, with #path@ref
  - ./team-defaults.yaml                              # string form: a local file
  - url: https://example.com/other.yaml               # object form
    auth: EXAMPLE_TOKEN
    checksum: sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef
  - git: github.com/org/repo
    path: .shipyard/shared.yaml
    ref: main
```

#### Entries

An entry is either a string or an object with exactly one of `url`, `git` or `file`.

| Field | Description |
|-------|-------------|
| `url` | https URL of the config document (plain `http://` is refused) |
| `git` | Git repository (`https://github.com/org/repo`, `github.com/org/repo`, `git@host:org/repo.git`, ...) |
| `path` | With `git`: the file inside the repository (default `.shipyard/shipyard.yaml`) |
| `ref` | With `git`: a branch, a tag or a full 40-character commit hash (default `main`) |
| `file` | A local path. A relative path is relative to the directory of the config file that contains the entry |
| `auth` | The **name** of an environment variable that holds an access token (never the token itself) |
| `checksum` | `url` entries only: `sha256:<hex>` of the expected content |

The string form is detected from its shape: `https://host/path` is a URL, anything with `.git` in the
path or a `#path@ref` fragment (`git@host:org/repo.git`, `ssh://...`, `github.com/org/repo#cfg.yaml@v2`)
is a git source, and `./x`, `../x`, `/abs` or `file:/abs` is a local file. A single string is also
accepted: `extends: https://example.com/shared.yaml`.

The remote config's format follows its file extension: `.yaml`/`.yml`, `.json` or `.toml`; anything
else is read as YAML.

#### What a remote config may contain

Only `templates`, `metadata`, `prerelease` and `extends`. Any other top-level key (`packages`,
`consignments`, `history`, `github`, or an unknown key) is an error that names the source and the
key. A remote config has no packages of its own, so it is validated on its own rules; the
"at least one package" rule applies only to the final merged config.

#### Precedence and merging

Later entries override earlier ones, and the local config overrides all of them. Merging is
granular:

| Section | Rule |
|---------|------|
| `templates` | Per slot (`changelog`, `tagName`, `releaseNotes`, `commitMessage`): taken from the highest-precedence config that sets it. Per-package `templates` are local-only |
| `metadata.fields` | By field `name`. A field with the same name in a higher-precedence config replaces the lower one entirely; other fields are kept. Lower-precedence fields come first, then fields only the higher-precedence config defines |
| `prerelease` | Wholesale. If a higher-precedence config sets any pre-release settings (stages or `snapshotTagTemplate`), they replace the lower ones entirely |

Everything else (`packages`, `consignments`, `history`, `github`) comes from the local file.

#### Nesting

A remote config may have its own `extends`. These are resolved depth-first: its bases are applied
beneath it. The local config's direct bases are depth 1 and nesting is limited to 5 levels; going
deeper is an error. A cycle (a config that, directly or not, extends itself) is an error that prints
the chain of sources. A file entry is only allowed in the local config and in configs that were
themselves loaded from a local file.

#### Templates in a remote config

A relative template `source` in a remote config is resolved against that config's own location:

- from a git repository: the same repository and ref (`./templates/x.tmpl` in a config at
  `.shipyard/shipyard.yaml` means `.shipyard/templates/x.tmpl`; it may not leave the repository)
- from a URL: resolved like a relative link on the same host
- from a local file: relative to that file's directory

On merge the source is rewritten to a fully qualified form (`git:<url>#<path>@<ref>`, an https URL or
an absolute file path), so `config show` prints where it really points. Inline templates, `builtin:`
names (the `builtin:` prefix is what marks a builtin; apart from the aliases `changelog` and
`release-notes`, a bare name is a file path) and sources that are
already absolute or fully qualified are left unchanged.

Templates that come from a remote config are fetched through the same cache as the config and, for
`git:`/https templates on the same host, with the same `auth`. Templates written in your local config
keep their normal, uncached behaviour.

#### Caching

Remote configs are cached under the user cache directory (`<cache dir>/shipyard/remote`; no cache is
used when it cannot be determined).

- A copy younger than 1 hour is used as is; an older one is refetched.
- If the refetch fails and an older copy exists, that stale copy is used and a warning is printed to
  stderr, once per source.
- A source pinned by a commit hash `ref` or a `checksum` never changes, so it is cached indefinitely.
- When the `CI` environment variable is set, the cache is skipped: remote configs are always fetched
  and a failed fetch is an error.
- `--refresh-config` (a global flag) forces a refetch of every remote config and of the templates
  they reference, whatever their age. [`shipyard validate`](./reference/validate.md) always does this.

#### Authentication

With no `auth`, no credentials are sent. With `auth: NAME`, the token is read from the environment
variable `NAME`; an empty or unset variable is an error. The token is sent only to that source (and to
template sources on the same host) and never appears in output, errors, `config show` or the cache.

`auth` may only be set in your local config (or in a config extended from a local file). A remote
config that sets `auth` on its own `extends` entries is an error, so a shared config cannot direct
your environment variables to a host of its choosing. Its bases on the same host inherit the `auth`
you gave it; bases on other hosts are fetched without credentials.

```yaml
extends:
  - git: https://github.com/my-org/private-config
    auth: PRIVATE_CONFIG_TOKEN
```

#### Pinning

Pin a git source to a full commit hash (`ref: 3f786850e387550fdab836ed7e6dc881de23001b`), or a URL
source to its content with `checksum: sha256:<hex>`. A checksum mismatch is always an error, even when a
cached copy exists. Any other algorithm prefix is rejected. There is no lockfile.

```bash
# compute the checksum
curl -fsSL https://example.com/shared-config.yaml | sha256sum
```

#### Failures

A remote config that cannot be fetched (and has no usable cached copy), fails its checksum, does not
parse or breaks the rules above is an error for **every** command, naming the source and the cause.
Shipyard never falls back to the local file alone.

#### Inspecting the result

- `shipyard config show` prints the merged config and where each template slot, metadata field and the
  pre-release section came from (`local` or the source). `--local` prints only the local file.
- `shipyard validate` refetches every source and fails on unreachable sources, disallowed keys, cycles,
  nesting that is too deep, checksum mismatches, and sources that could only be served from a stale
  cache.
- `shipyard init --remote <source>` fetches and validates the source before writing anything.

Commands that write the config (`init`) only ever write the local config, never the merged one.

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
| `python` | `pyproject.toml`, `__version__.py` or `setup.py` | Python packages |
| `helm` | `Chart.yaml` | Helm charts |
| `cargo` | `Cargo.toml` | Rust crates |
| `deno` | `deno.json` or `deno.jsonc` | Deno modules |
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
