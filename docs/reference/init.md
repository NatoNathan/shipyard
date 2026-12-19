# init - Set sail - prepare your repository

## Synopsis

```bash
shipyard init [OPTIONS]
shipyard setup [OPTIONS]
```

**Aliases:** `setup`

## Description

The `init` command prepares a repository for versioning with Shipyard. It:

1. Verifies the current directory is a git repository
2. Creates the `.shipyard/` directory structure
3. Detects packages in the repository
4. Generates `shipyard.yaml` configuration
5. Initializes an empty `history.json`

Supports interactive mode (prompts for configuration) and non-interactive mode (`--yes`).

**Maritime Metaphor**: Prepare your repository for the versioning voyage ahead—set up cargo manifests, navigation charts, and the captain's log.

## Global Options

These global options are provided by the root command:

| Option | Short | Description |
|--------|-------|-------------|
| `--json` | `-j` | Output in JSON format |
| `--quiet` | `-q` | Suppress non-error output |
| `--verbose` | `-v` | Verbose output |
| `--refresh-config` | | Refetch remote configs instead of using the cache |

## Options

### `--force`, `-f`

Force re-initialization if already initialized.

```bash
shipyard init --force
```

### `--remote <source>`, `-r`

Write an `extends` entry for a remote configuration source: an https URL, a git URL with
`#path@ref` (path defaults to `.shipyard/shipyard.yaml`, ref to `main`), or a local path. The source
is fetched and validated once, before anything is written, so a bad URL, an unreachable repository, a
disallowed key or a cycle fails `init` with the cause and leaves the repository untouched. A relative
local path is given relative to the working directory and stored relative to `.shipyard/`.

From then on every command fetches and merges it. See [`extends`](../configuration.md#extends) for
the merge rules, caching, `auth` and pinning.

```bash
shipyard init --remote https://example.com/shipyard-config.yaml
shipyard init --remote github.com/my-org/shipyard-config#.shipyard/shipyard.yaml@v3
shipyard init --remote ./team-defaults.yaml
```

The written entry is the structured form (`url:`, or `git:`/`path:`/`ref:`, or `file:`); add `auth:`
or `checksum:` to it by hand if you need them.

### `--yes`, `-y`

Skip all prompts and accept defaults. Uses auto-detected packages.

```bash
shipyard init --yes
```

## Examples

### Interactive Mode (Default)

```bash
shipyard init
```

Prompts for:
- Repository type (single package or monorepo)
- Package selection/configuration
- Package details (name, path, ecosystem)

### Non-Interactive Mode

```bash
shipyard init --yes
```

Uses auto-detected packages or creates a default package if none found.

### Re-initialize

```bash
shipyard init --force
```

### With Remote Config

```bash
shipyard init --remote https://example.com/shared-config.yaml
```

## Output

On success:

```
✓ Shipyard initialized successfully

Configuration:          .shipyard/shipyard.yaml
Consignments directory: .shipyard/consignments
History file:           .shipyard/history.json
```

## Created Files

| Path | Description |
|------|-------------|
| `.shipyard/shipyard.yaml` | Main configuration file |
| `.shipyard/consignments/` | Directory for pending consignments |
| `.shipyard/history.json` | Version history (empty array initially) |
| `.shipyard/.gitignore` | Ignores the `*.lock` files that guard `history.json` and `prerelease.yml` |

## Exit Codes

| Code | Meaning |
|------|---------|
| 0 | Success - repository initialized |
| 1 | Error - not a git repo, already initialized, or file operation failed |

## Behavior Details

### Package Detection

Automatically detects packages by looking for:
- `package.json` (npm)
- `go.mod` (Go)
- `Cargo.toml` (Cargo)
- `Chart.yaml` (Helm)
- `setup.py` / `pyproject.toml` (Python)
- `deno.json` (Deno)

### Already Initialized

Without `--force`, returns an error if `.shipyard/shipyard.yaml` exists.

### Git Requirement

Must be run inside a git repository.

### Default Package

If no packages are detected in `--yes` mode, creates a default package:

```yaml
packages:
  - name: default
    path: ./
    ecosystem: go
```

### Tag Template

With one package, `init` uses the default tag template, `v{{ .Version }}`.

With more than one package, it writes a per-package template instead, because two packages at the
same version would otherwise get the same tag:

```yaml
templates:
  tagName:
    inline: "{{ .Package }}/v{{ .Version }}"
```

A tag template you've already set (anything other than `builtin:default`) is kept. If you later add a
second package to a single-package config by hand, change `tagName` yourself: `shipyard version`
refuses to run when two packages would render the same tag.

## Related Commands

- [`add`](./add.md) - Create consignments after initialization
- [`status`](./status.md) - View pending consignments

## See Also

- [Configuration Reference](../configuration.md) - Full shipyard.yaml format
- [Getting Started](../../README.md#basic-usage) - First-time setup guide