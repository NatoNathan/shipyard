# Shipyard Configuration Reference

This document provides a comprehensive reference for the `.shipyard/shipyard.yaml` configuration file.

## Configuration File Location

- **Default**: `.shipyard/shipyard.yaml`

## Configuration Structure

```yaml
# Remote configs merged beneath this file (see "Remote Configuration (`extends`)")
extends:
  - string                    # URL, git URL#path@ref, or local path
  - url: string               # or an object: url | git (+ path, ref) | file
    auth: string              # Optional: NAME of an env var holding a token
    checksum: string          # Optional, url only: sha256:<hex>

# Package definitions
packages:
  - name: string              # Required: Package identifier
    path: string              # Required: Path to package directory
    ecosystem: string         # Required: go, npm, python, helm, cargo, deno
    versionFiles: []string    # Optional: ["tag-only"] to read/write no version file, git tags only
    options:                  # Optional: Ecosystem-specific options (map[string]interface{})
      appDependency: string   # Helm only: package whose version becomes appVersion
    dependencies:             # Optional: Package dependencies
      - package: string       # Required: Dependency package name
        strategy: string      # Optional: linked (default) or fixed
    templates:                # Optional: Package-specific templates (only tagName is read)
      tagName:
        source: string        # or inline: string

# Global templates
# Each template is a map; a bare string fails to load.
templates:
  changelog:
    source: string            # Template source (builtin:*, path, URL). inline is ignored
  tagName:
    source: string            # or inline: string. Multi-line output makes an annotated tag
  releaseNotes:               # Not read by any command yet
    source: string
    inline: string
  commitMessage:
    source: string            # inline is ignored

# Consignment configuration
consignments:
  path: string                # Default: .shipyard/consignments

# Custom metadata fields for consignments
metadata:
  fields:
    - name: string            # Required: Field name
      required: boolean       # Optional: Is field required
      type: string            # Optional: string, int, list, map
      allowedValues: []string # Optional: Allowed values

# History configuration
history:
  path: string                # Default: .shipyard/history.json

# GitHub integration
github:
  owner: string               # Required for releases: GitHub org/user
  repo: string                # Required for releases: Repository name
```

## Package Configuration

### Required Fields

#### name

Unique identifier for the package. Used in consignments, tags, and commands.

```yaml
packages:
  - name: my-api
```

**Rules:**
- Must be unique across all packages
- Case-sensitive
- No spaces (use hyphens or underscores)
- Used in git tags (e.g., `my-api/v1.2.3`)

#### path

Relative path from repository root to package directory.

```yaml
packages:
  - name: my-api
    path: packages/api
```

**Rules:**
- Relative to repository root
- Must stay inside the repository: absolute paths and `..` escapes are rejected at load time
- Must exist in filesystem

#### ecosystem

Package manager/ecosystem type.

```yaml
packages:
  - name: my-api
    path: packages/api
    ecosystem: npm
```

**Supported Ecosystems:**

| Ecosystem | Version Files | Format |
|-----------|---------------|--------|
| `go` | `version.go`, `go.mod` | `const Version = "X.Y.Z"` or `// version: X.Y.Z` |
| `npm` | `package.json` | `"version": "X.Y.Z"` |
| `python` | `pyproject.toml`, `setup.py`, `__version__.py` | Various |
| `helm` | `Chart.yaml` | `version: X.Y.Z` |
| `cargo` | `Cargo.toml` | `version = "X.Y.Z"` |
| `deno` | `deno.json`, `deno.jsonc` | `"version": "X.Y.Z"` |

### Optional Fields

#### versionFiles

Set `versionFiles: [tag-only]` for a package that has no version file and is versioned by git tags
alone (common for Go libraries). Other values are not used to locate version files today; each
ecosystem finds its own file in the package `path`.

```yaml
packages:
  - name: my-lib
    path: ./
    ecosystem: go
    versionFiles:
      - tag-only
```

#### dependencies

Define relationships between packages for version propagation.

```yaml
packages:
  - name: api
    path: packages/api
    ecosystem: npm

  - name: sdk
    path: packages/sdk
    ecosystem: npm
    dependencies:
      - package: api
        strategy: linked
```

**Dependency Types:**

1. **linked** - Dependent version follows dependency version
   ```yaml
   dependencies:
     - package: shared-lib
       strategy: linked
   ```
   - When `shared-lib` gets minor bump, dependent gets minor bump
   - When `shared-lib` gets major bump, dependent gets major bump
   - Keeps versions synchronized

2. **fixed** - No propagation
   ```yaml
   dependencies:
     - package: shared-lib
       strategy: fixed
   ```
   - When `shared-lib` changes, the dependent is not bumped
   - The dependent only bumps when it has a consignment of its own

A package bumped only through propagation still gets a history entry, changelog section and tag,
summarised as `Updated dependencies: shared-lib 1.3.0`.

**Multiple Dependencies:**

```yaml
packages:
  - name: web-app
    path: apps/web
    ecosystem: npm
    dependencies:
      - package: api-client
        strategy: linked
      - package: ui-components
        strategy: linked
      - package: utils
        strategy: fixed
```

**Rules:**
- Dependency package must be defined in configuration
- Circular dependencies are detected and reported
- Dependencies are resolved in topological order

#### templates (Package-Specific)

Override global templates for specific packages.

```yaml
packages:
  - name: go-cli
    path: packages/cli
    ecosystem: go
    templates:
      tagName:
        source: builtin:go        # go-cli/v1.2.3

  - name: npm-lib
    path: packages/lib
    ecosystem: npm
    templates:
      tagName:
        source: builtin:npm       # npm-lib@1.2.3
```

**Precedence (tagName only; other templates are global):**
1. Package-specific templates (highest)
2. Global templates
3. Built-in defaults (lowest)

In a repo with more than one package, every package must render a distinct tag. `shipyard version`
fails otherwise, and `shipyard init` writes `tagName: {inline: "{{ .Package }}/v{{ .Version }}"}`
for monorepos.

#### options

Ecosystem-specific configuration options.

```yaml
packages:
  - name: myapp
    path: ./
    ecosystem: go

  - name: myapp-chart
    path: ./charts/myapp
    ecosystem: helm
    options:
      appDependency: myapp  # Helm-specific option
    dependencies:
      - package: myapp
        strategy: linked
```

**Helm Options:**

##### appDependency

Synchronizes the chart's `appVersion` field to a dependency package's version.

```yaml
options:
  appDependency: myapp  # Package name to track for appVersion
```

**How It Works:**
- Chart's `version` field: Tracks the chart's own semantic version
- Chart's `appVersion` field: Syncs to the specified package's version

**Example Workflow:**

Initial state:
```yaml
# Chart.yaml
version: 0.1.0
appVersion: "1.0.0"
```

After `myapp` bumps to 1.2.0:
```yaml
# Chart.yaml
version: 0.2.0      # Propagated minor bump (linked dependency)
appVersion: "1.2.0"  # Synced from myapp
```

After chart-only change (update labels):
```yaml
# Chart.yaml
version: 0.2.1      # Chart's patch bump
appVersion: "1.2.0"  # Unchanged (still tracking myapp)
```

**Use Cases:**
- Helm charts that deploy applications
- Separating chart version from application version
- Tracking deployed application version in chart metadata
- Independent evolution of chart and application versions

**Validation:**
- appDependency package must exist in configuration
- Configuration validation enforces this at `shipyard validate`

## Template Configuration

Templates control output format for changelogs, tags, and release notes.

### Template Sources

#### Built-in Templates

```yaml
templates:
  changelog:
    source: builtin:default
```

**Available Built-ins:**

| Template | Builtins |
|----------|----------|
| `changelog` | `builtin:default`, `builtin:keepachangelog` |
| `tagName` | `builtin:default` (`v1.2.3`), `builtin:go` (`pkg/v1.2.3`), `builtin:npm` (`pkg@1.2.3`), `builtin:go-annotated`, `builtin:detailed-annotated` |
| `commitMessage` | `builtin:default`, `builtin:detailed` |
| release notes (`release-notes --template`) | `builtin:default`, `builtin:grouped` |

#### File Templates

```yaml
templates:
  changelog:
    source: ./templates/changelog.tmpl
```

**Rules:**
- Path relative to repository root
- Must be valid Go template
- File must exist

#### Remote Templates

```yaml
templates:
  changelog:
    source: https://raw.githubusercontent.com/org/repo/main/templates/changelog.tmpl  # https only; http:// is refused
```

**Supported:**
- HTTPS URLs
- Git repository URLs
- GitHub raw URLs

#### Inline Templates

```yaml
templates:
  releaseNotes:
    inline: |
      # {{.Package}} {{.Version}}

      {{range .Consignments}}
      - {{.Summary}}
      {{end}}
```

**Use Cases:**
- Simple templates
- Quick customization
- No external file needed

`inline` is only read for `tagName` today. `changelog` and `commitMessage` read `source` only, and
`releaseNotes` is not read by any command yet.

### Template Types

#### changelog

Generates CHANGELOG.md content.

```yaml
templates:
  changelog:
    source: builtin:keepachangelog
```

**Template Data:**
```go
{
  Package: string            // package name
  LatestVersion: string      // newest version
  Entries: []HistoryEntry    // all history entries, newest first
}
```

See `references/templates.md` for the full data of every template.

#### tagName

Generates git tag names.

```yaml
templates:
  tagName:
    source: builtin:npm
```

**Output Examples:**
- `builtin:default` → `v1.2.3` (single-package repos only)
- `builtin:go` → `my-package/v1.2.3`
- `builtin:npm` → `my-package@1.2.3`
- Custom → `release/my-package/1.2.3`

**Template Data:**
```go
{
  Package: string
  Version: string
}
```

#### Annotated tags

There is no separate tag message template. A `tagName` template whose output has a blank line after
the first line creates an annotated tag: the first line is the tag name and the rest is the message.
`builtin:go-annotated` and `builtin:detailed-annotated` work this way.

#### releaseNotes

Intended for GitHub release notes, but not read by any command yet: `release` uses the built-in notes
and `release-notes` takes `--template <builtin|file>` instead.

```yaml
templates:
  releaseNotes:
    source: builtin:default
```

**Template Data:**
```go
{
  Package: string
  Version: string
  Tag: string
  Consignments: []Consignment
}
```

#### commitMessage

Generates version bump commit messages.

Only `source` is read, so put a custom template in a file:

```yaml
templates:
  commitMessage:
    source: .shipyard/templates/commit.tmpl
```

```gotemplate
chore: release {{ range $i, $p := .Packages }}{{ if $i }}, {{ end }}{{ $p.Name }} v{{ $p.NewVersion }}{{ end }}

{{ range .Packages }}- {{ .Name }}: {{ .OldVersion }} → {{ .NewVersion }} ({{ .ChangeType }})
{{ end }}
```

**Template Data:**
```go
{
  Packages: []{ Name, OldVersion, NewVersion, ChangeType: string }
  Consignments: []Consignment
  Date: time.Time
  Metadata: map[string]any
}
```

### Template Functions

Templates have access to these functions:

**String Functions:**
- `upper`, `lower`, `title` - Case conversion
- `trim`, `trimPrefix`, `trimSuffix` - Whitespace/string trimming
- `replace` - String replacement
- `split`, `join` - String splitting/joining

**Collection Functions:**
- `range` - Iterate over collections
- `len` - Collection length
- `index` - Access by index

**Date Functions:**
- `now` - Current timestamp
- `date` - Format dates

**Conditional Functions:**
- `if`, `else` - Conditionals
- `eq`, `ne`, `lt`, `gt` - Comparisons

## Consignment Configuration

### path

Directory for consignment files.

```yaml
consignments:
  path: .shipyard/consignments
```

**Default:** `.shipyard/consignments`

### metadata.fields

Define custom metadata fields for consignments.

```yaml
metadata:
  fields:
    - name: author
      required: true
    - name: issue
      required: false
    - name: reviewer
      required: false
    - name: priority
      allowedValues:
        - high
        - medium
        - low
```

**Field Properties:**

- `name` (required) - Field identifier
- `required` (optional) - Is field mandatory
- `type` (optional) - `string`, `int`, `list` or `map`
- `allowedValues` (optional) - Allowed values (enum)
- `default`, `description`, `pattern`, `minLength`/`maxLength`, `min`/`max`, `itemType`, `minItems`/`maxItems` (optional)

**Usage:**

```bash
shipyard add --metadata author=dev@example.com --metadata issue=JIRA-123
```

**Validation** (only in `shipyard add`; see [metadata.md](./metadata.md) for full rules and examples):
- Keys not in configuration are accepted and stored as strings (not rejected)
- Required fields must be provided and non-empty, unless they have a `default` (which is then written)
- String fields: `allowedValues`, `pattern` (unanchored Go regex), `minLength`/`maxLength`
- Int fields: `min`/`max`; list fields: `itemType`, `minItems`/`maxItems`; map fields: JSON object only
- `allowedValues`/`pattern` are ignored on non-string fields (an int field with `allowedValues` accepts any int)
- `default` is written to the consignment when the field is left out (v0.8.1+; earlier versions dropped it)
- Hand-edited consignments and `shipyard validate` are not checked

## History Configuration

### path

Location of history archive file.

```yaml
history:
  path: .shipyard/history.json
```

**Default:** `.shipyard/history.json`

**Format:**

```json
[
  {
    "version": "1.2.3",
    "package": "my-api",
    "tag": "my-api/v1.2.3",
    "timestamp": "2024-01-15T10:30:00Z",
    "consignments": [
      {
        "id": "20240115-103000-abc123",
        "summary": "Add new feature",
        "changeType": "minor"
      }
    ]
  }
]
```

## GitHub Configuration

### owner

GitHub organization or username.

```yaml
github:
  owner: myorg
```

**Required for:** `shipyard release` command

### repo

GitHub repository name.

```yaml
github:
  repo: myrepo
```

**Required for:** `shipyard release` command

**Authentication:**

Set `GITHUB_TOKEN` environment variable with `repo` scope:

```bash
export GITHUB_TOKEN=ghp_xxxxxxxxxxxxx
shipyard release --package my-api
```

## Configuration Examples

### Single Package Repository

```yaml
packages:
  - name: my-app
    path: .
    ecosystem: go

templates:
  tagName:
    source: builtin:go
  changelog:
    source: builtin:default

history:
  path: .shipyard/history.json

github:
  owner: myorg
  repo: my-app
```

### Monorepo with Dependencies

```yaml
packages:
  - name: shared-types
    path: packages/types
    ecosystem: npm

  - name: api
    path: packages/api
    ecosystem: npm
    dependencies:
      - package: shared-types
        strategy: linked

  - name: sdk
    path: packages/sdk
    ecosystem: npm
    dependencies:
      - package: api
        strategy: linked
      - package: shared-types
        strategy: linked

  - name: web
    path: apps/web
    ecosystem: npm
    dependencies:
      - package: sdk
        strategy: linked

templates:
  tagName:
    source: builtin:npm
  changelog:
    source: builtin:grouped

github:
  owner: myorg
  repo: monorepo
```

### Multi-Ecosystem Monorepo

```yaml
packages:
  - name: go-api
    path: services/api
    ecosystem: go
    templates:
      tagName:
        source: builtin:go

  - name: python-worker
    path: services/worker
    ecosystem: python

  - name: go-api-chart
    path: deploy/charts/api
    ecosystem: helm
    options:
      appDependency: go-api  # Chart appVersion tracks go-api version
    dependencies:
      - package: go-api
        strategy: linked      # Chart version bumps when go-api bumps

  - name: rust-cli
    path: cli
    ecosystem: cargo

templates:
  changelog:
    source: ./templates/changelog.tmpl
  releaseNotes:
    inline: |
      # {{.Package}} {{.Version}}
      {{range .Consignments}}
      - [{{.ChangeType}}] {{.Summary}}
      {{end}}

metadata:
  fields:
    - name: author
      required: true
    - name: issue
      required: false

github:
  owner: myorg
  repo: platform
```

### Custom Metadata Fields

```yaml
packages:
  - name: my-api
    path: .
    ecosystem: npm

metadata:
  fields:
    - name: issue
      required: true
      pattern: "^[A-Z]+-[0-9]+$"
    - name: team
      required: true
      allowedValues: [platform, web, data]
    - name: migration
      description: What users must change
    - name: labels
      type: list
      maxItems: 5

templates:
  changelog:
    source: builtin:keepachangelog   # prints (#<issue>) per change
```

`templates.releaseNotes` is not read by any command, so put custom release-notes templates in a file and pass `shipyard release-notes --template <file>`. More examples in [metadata.md](./metadata.md).

## Configuration Validation

Validate configuration with:

```bash
shipyard validate
```

**Checks:**
- YAML syntax
- Required fields present
- Package names unique
- Dependency references valid
- No circular dependencies
- Template sources accessible

**Common Errors:**

- **"Package not found"** - Dependency references non-existent package
- **"Circular dependency detected"** - Dependency cycle exists
- **"Duplicate package name"** - Multiple packages with same name
- **"Template not found"** - Template file doesn't exist
- **"Invalid ecosystem"** - Unsupported ecosystem type

## Remote Configuration (`extends`)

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

### Entries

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

### What a remote config may contain

Only `templates`, `metadata`, `prerelease` and `extends`. Any other top-level key (`packages`,
`consignments`, `history`, `github`, or an unknown key) is an error that names the source and the
key. A remote config has no packages of its own, so it is validated on its own rules; the
"at least one package" rule applies only to the final merged config.

### Precedence and merging

Later entries override earlier ones, and the local config overrides all of them. Merging is
granular:

| Section | Rule |
|---------|------|
| `templates` | Per slot (`changelog`, `tagName`, `releaseNotes`, `commitMessage`): taken from the highest-precedence config that sets it. Per-package `templates` are local-only |
| `metadata.fields` | By field `name`. A field with the same name in a higher-precedence config replaces the lower one entirely; other fields are kept. Lower-precedence fields come first, then fields only the higher-precedence config defines |
| `prerelease` | Wholesale. If a higher-precedence config sets any pre-release settings (stages or `snapshotTagTemplate`), they replace the lower ones entirely |

Everything else (`packages`, `consignments`, `history`, `github`) comes from the local file.

### Nesting

A remote config may have its own `extends`. These are resolved depth-first: its bases are applied
beneath it. The local config's direct bases are depth 1 and nesting is limited to 5 levels; going
deeper is an error. A cycle (a config that, directly or not, extends itself) is an error that prints
the chain of sources. A file entry is only allowed in the local config and in configs that were
themselves loaded from a local file.

### Templates in a remote config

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

### Caching

Remote configs are cached under the user cache directory (`<cache dir>/shipyard/remote`; no cache is
used when it cannot be determined).

- A copy younger than 1 hour is used as is; an older one is refetched.
- If the refetch fails and an older copy exists, that stale copy is used and a warning is printed to
  stderr, once per source.
- A source pinned by a commit hash `ref` or a `checksum` never changes, so it is cached indefinitely.
- When the `CI` environment variable is set, the cache is skipped: remote configs are always fetched
  and a failed fetch is an error.
- `--refresh-config` (a global flag) forces a refetch of every remote config and of the templates
  they reference, whatever their age. `shipyard validate` always does this.

### Authentication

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

### Pinning

Pin a git source to a full commit hash (`ref: 3f786850e387550fdab836ed7e6dc881de23001b`), or a URL
source to its content with `checksum: sha256:<hex>`. A checksum mismatch is always an error, even when a
cached copy exists. Any other algorithm prefix is rejected. There is no lockfile.

```bash
# compute the checksum
curl -fsSL https://example.com/shared-config.yaml | sha256sum
```

### Failures

A remote config that cannot be fetched (and has no usable cached copy), fails its checksum, does not
parse or breaks the rules above is an error for **every** command, naming the source and the cause.
Shipyard never falls back to the local file alone.

### Inspecting the result

- `shipyard config show` prints the merged config and where each template slot, metadata field and the
  pre-release section came from (`local` or the source). `--local` prints only the local file.
- `shipyard validate` refetches every source and fails on unreachable sources, disallowed keys, cycles,
  nesting that is too deep, checksum mismatches, and sources that could only be served from a stale
  cache.
- `shipyard init --remote <source>` fetches and validates the source before writing anything.

Commands that write the config (`init`) only ever write the local config, never the merged one.

### Typical use

An organisation publishes shared templates, metadata fields and pre-release stages once; each repository
extends it and keeps its own packages:

```yaml
# .shipyard/shipyard.yaml
extends:
  - git: github.com/my-org/shipyard-config
    ref: v3
packages:
  - name: my-app
    path: .
    ecosystem: npm
```

```bash
shipyard init --remote github.com/my-org/shipyard-config#.shipyard/shipyard.yaml@v3
shipyard config show          # merged config with origins
shipyard config show --local  # the local file only
shipyard validate             # refetches every source
```

## Best Practices

### Package Organization

- Use consistent naming (lowercase with hyphens)
- Group related packages in monorepo
- Define dependencies explicitly
- Use semantic paths (packages/, apps/, services/)

### Template Management

- Start with built-in templates
- Customize only when needed
- Store custom templates in version control
- Test templates with `--preview`

### Metadata Fields

- Keep field definitions consistent across repos (remote config isn't implemented yet, so copy them)
- Make critical fields required (author, issue)
- Use `allowedValues` for enum fields (it also makes `release-notes --filter` reject typos)
- Keep field names simple and consistent

### Dependency Strategy

- Use `linked` for tightly coupled packages
- Use `fixed` for loosely coupled packages
- Document dependency relationships
- Test propagation with `--preview`

### GitHub Integration

- Store token in CI/CD secrets
- Use fine-grained personal access tokens
- Limit token scope to `repo`
- Set owner/repo once in configuration
