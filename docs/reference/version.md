# version - Set sail to the next port

## Synopsis

```bash
shipyard version [OPTIONS]
shipyard bump [OPTIONS]
shipyard sail [OPTIONS]
```

**Aliases:** `bump`, `sail`

## Description

The `version` command processes pending consignments and creates new package versions. It:

1. Calculates new version numbers based on change types
2. Updates ecosystem-specific version files
3. Archives consignments to history
4. Generates changelogs from complete history
5. Creates a git commit and tags

**Maritime Metaphor**: The ship leaves port with its cargo (consignments), and each package reaches its next destination (version).

## Global Options

These global options are provided by the root command:

| Option | Short | Description |
|--------|-------|-------------|
| `--json` | `-j` | Output in JSON format |
| `--quiet` | `-q` | Suppress non-error output |
| `--verbose` | `-v` | Verbose output |

## Options

### `--preview`

Show what changes would be made without applying them.

```bash
shipyard version --preview
```

### `--no-commit`

Apply version changes but skip creating a git commit. Tags are also skipped.

```bash
shipyard version --no-commit
```

### `--no-tag`

Create the commit but skip creating git tags.

```bash
shipyard version --no-tag
```

### `--package <name>`

Process consignments only for specified package(s). Can be repeated.

```bash
shipyard version --package my-api
shipyard version --package cli --package sdk
```



## Workflow

The command executes these phases:

1. **Validation** - Read and validate pending consignments
2. **Dependency Graph** - Build package dependency map
3. **Version Calculation** - Determine new versions based on change types
4. **Preview** (if `--preview`) - Display changes and exit
5. **Update Version Files** - Write new versions to ecosystem files
6. **Generate Tags** - Render tag names and messages from templates
7. **Archive Consignments** - Append to `history.json` with version context
8. **Generate Changelogs** - Regenerate from complete history (including new version)
9. **Delete Consignments** - Remove processed `.md` files
10. **Git Operations** - Create commit and tags (unless `--no-commit`)

**Note**: Changelogs are generated *after* archiving so the new version appears in the output.

## Configuration

Configuration is read from `.shipyard/shipyard.yaml`:

```yaml
packages:
  - name: my-api
    path: packages/api
    ecosystem: npm
    templates:                           # optional, overrides global (only tagName is read per package)
      tagName:
        source: builtin:npm
    dependencies:                        # optional
      - package: shared-types
        strategy: linked  # or: fixed

templates:
  changelog:
    source: builtin:default              # or path to .tmpl file
  tagName:
    source: builtin:go                   # or inline: "{{ .Package }}/v{{ .Version }}"
  commitMessage:
    source: builtin:default              # or path to .tmpl file

consignments:
  path: .shipyard/consignments

history:
  path: .shipyard/history.json
```

### Supported Ecosystems

- **go** - `version.go` (`const Version = "X.Y.Z"`) or a `// version: X.Y.Z` comment in `go.mod` (or tag-only)
- **npm** - `package.json`
- **python** - `pyproject.toml`, `__version__.py`, or `setup.py`
- **helm** - `Chart.yaml`
- **cargo** - `Cargo.toml`
- **deno** - `deno.json`

### Template Options

Templates are configured globally under `templates:` with `source:` (file path or builtin) or `inline:` (embedded template).
`version` reads `changelog` and `commitMessage` from `source` only, and `tagName` from either.

**Builtins**:
- changelog: `builtin:default`, `builtin:keepachangelog`
- tagName: `builtin:default` (`v1.2.3`), `builtin:go` (`pkg/v1.2.3`), `builtin:npm` (`pkg@1.2.3`), `builtin:go-annotated`, `builtin:detailed-annotated`
- commitMessage: `builtin:default`, `builtin:detailed`

See [Configuration Reference](../configuration.md#what-each-template-is-used-for) for which template each command reads.

See [Tag Generation Guide](../tag-generation.md) for template details.

## Examples

### Basic Usage

```bash
shipyard version
```

```
📦 Versioning packages...
  - my-api: 1.2.3 → 1.3.0 (minor)
  - shared-types: 0.5.0 → 0.5.1 (patch)
✓ Created commit: "chore: release my-api v1.3.0, shared-types v0.5.1"
✓ Created tags: my-api/v1.3.0, shared-types/v0.5.1
```

### Preview Changes

```bash
shipyard version --preview
```

```
📦 Preview: Version changes
  - my-api: 1.2.3 → 1.3.0 (minor)
    - 20240130-120000-abc123: Add new API endpoint

ℹ Preview mode: no changes made
```

### Manual Review Before Commit

```bash
shipyard version --no-commit
git diff
git add -A && git commit -m "chore: release my-api v1.3.0"
git tag -a my-api/v1.3.0 -m "Release my-api v1.3.0"
```

## Exit Codes

| Code | Meaning |
|------|---------|
| 0 | Success (or no consignments to process) |
| 1 | Error - validation, file, or git operation failed |

## Behavior Details

### No Consignments

Exits successfully with no-op message.

### Package Filtering

With `--package`, unmatched consignments remain in `.shipyard/consignments/`.

### Version Propagation

When a dependency is versioned, dependents are also bumped:
- **linked**: Same change type as the dependency (or as remapped by `bumpMapping`)
- **fixed**: No propagation. The dependent keeps its version until it has a consignment of its own

A package bumped only through propagation (or because it shares a dependency cycle) still gets a
history entry, a changelog section and a tag. Its entry reads
`Updated dependencies: <package> <version>, ...`, so `release` and `release-notes` find that version
like any other.

### Versions After a Pre-release

If a package's version file holds a pre-release (for example after `version prerelease`), `version`
releases that pre-release's target instead of bumping past it. The rule is the same as npm's
`semver.inc`:

| Current | Change | Result |
|---------|--------|--------|
| `1.1.0-rc.1` | patch | `1.1.0` |
| `1.1.0-rc.1` | minor | `1.1.0` |
| `1.1.0-rc.1` | major | `2.0.0` |
| `1.1.1-rc.1` | minor | `1.2.0` |

A pending consignment larger than the pre-release's target still moves the target up.

### Tag Collisions

If two packages would get the same tag name, `version` fails before changing any file. This happens in
a monorepo whose tag template doesn't include the package name, such as the single-package default
`v{{ .Version }}`. Use a per-package template:

```yaml
templates:
  tagName:
    inline: "{{ .Package }}/v{{ .Version }}"
```

`shipyard init` writes this template for you when it detects more than one package.

### Failure and Rollback

If applying versions fails part-way, including an internal panic, `version` restores the version files,
history and changelogs it had changed, and creates no commit or tag.

### Consignment Validation

Consignment IDs must match the safe ID format (letters, digits, `-`, `_`, `.`; no `..` or path
separators). If any consignment file has an invalid ID or doesn't parse, `version` (and
`prerelease`, `promote`, `snapshot`) fails and names the file, rather than releasing without that
change. Files with Windows (CRLF) line endings are accepted.

### Staged Changes

`version` commits the whole git index, so it refuses to start while unrelated changes are staged.
Commit or unstage them first, or use `--no-commit`. The same applies to `prerelease`, `promote` and
`snapshot`.

### Pre-release State

`version` removes the released packages from `.shipyard/prerelease.yml`. With `--package`, other
packages keep their stage and counter; the file is deleted once no package is left in it.

### Tag Format

Tags follow git commit message format:
- Single line → lightweight tag
- Multiple lines (blank line separator) → annotated tag with message body

### Git Requirements

- Repository must be initialized
- Working directory must be clean
- `user.name` and `user.email` must be configured

## Related Commands

- [`consign`](./add.md) - Record a new change
- [`releasenotes`](./release-notes.md) - Generate release notes from history
- [`changelog`](./release-notes.md) - Generate changelog from history

## See Also

- [Tag Generation Guide](../tag-generation.md)
- [Configuration Reference](../configuration.md)
- [Consignment Format](../consignment-format.md)