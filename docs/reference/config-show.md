# config show - Read the ship's charter

## Synopsis

```bash
shipyard config show [OPTIONS]
shipyard config view [OPTIONS]
shipyard cfg show [OPTIONS]
shipyard cfg view [OPTIONS]
```

**Aliases:** `view` (for `show`), `cfg` (for `config`)

## Description

The `config show` command displays the current shipyard configuration with all defaults applied. It:

1. Loads the configuration from `.shipyard/shipyard.yaml`
2. Fetches and merges any remote configs listed in [`extends`](../configuration.md#extends)
3. Applies default values for unset fields
4. Outputs the full resolved configuration, with where each value came from

Outputs as YAML by default, or JSON with the `--json` flag. With `--local` it prints only the local
file, as written, without fetching anything.

**Maritime Metaphor**: Read the ship's charter—see the full orders including all standing instructions.

## Global Options

These global options are provided by the root command:

| Option | Short | Description |
|--------|-------|-------------|
| `--json` | `-j` | Output in JSON format |
| `--quiet` | `-q` | Suppress non-error output |
| `--verbose` | `-v` | Verbose output |
| `--refresh-config` | | Refetch remote configs (and their templates) instead of using the cache |

## Options

| Option | Description |
|--------|-------------|
| `--local` | Show only the local config file as written: `extends` is not resolved, nothing is fetched and no defaults are added |

## Examples

### Default YAML Output

```bash
shipyard config show
```

```yaml
packages:
  - name: core
    path: ./core
    ecosystem: go
    dependencies: []
templates:
  changelog:
    source: builtin:default
  tagname:
    source: builtin:default
  releasenotes:
    source: builtin:default
consignments:
  path: .shipyard/consignments
history:
  path: .shipyard/history.json
github:
  owner: ""
  repo: ""
prerelease:
  stages: []
```

### JSON Output

```bash
shipyard config show --json
```

```json
{
  "Packages": [
    {
      "Name": "core",
      "Path": "./core",
      "Ecosystem": "go"
    }
  ],
  "Templates": {
    "Changelog": { "Source": "builtin:default" },
    "TagName": { "Source": "builtin:default" }
  }
}
```

### Origins

When the config extends remote configs, `config show` also says where the winning value of each
template slot, each metadata field and the pre-release section came from: `local`, or the canonical
form of the remote source (`https://...`, `git:<url>#<path>@<ref>` or `file:<path>`).

In YAML the origins are a trailing comment block, so the output is still the config:

```yaml
templates:
  changelog:
    source: git:https://github.com/org/cfg#.shipyard/templates/changelog.tmpl@v3
  commitMessage:
    inline: local commit
# ...

# Origins (where each value comes from):
#   metadata.fields.ticket: git:https://github.com/org/cfg#.shipyard/shipyard.yaml@v3
#   templates.changelog: git:https://github.com/org/cfg#.shipyard/shipyard.yaml@v3
#   templates.commitMessage: local
```

With `--json` they are a separate top-level `origins` object, so the config's shape is unchanged:

```json
{
  "Packages": [ ... ],
  "Templates": { ... },
  "origins": {
    "templates.changelog": "git:https://github.com/org/cfg#.shipyard/shipyard.yaml@v3",
    "templates.commitMessage": "local",
    "metadata.fields.ticket": "git:https://github.com/org/cfg#.shipyard/shipyard.yaml@v3"
  }
}
```

Keys are `templates.<slot>`, `metadata.fields.<name>` and `prerelease`; only values that are set
are listed. Tokens are never printed: `auth` shows only the name of the environment variable.

### Only the Local File

```bash
shipyard config show --local
```

Prints the local file as written (and no origins). Use it to see what to edit, since commands that
write the config only ever write the local file.

### Multi-Package Repository

```bash
shipyard config show
```

Shows all packages, their ecosystems, dependency relationships, and template overrides.

## Exit Codes

| Code | Meaning |
|------|---------|
| 0 | Success - configuration displayed |
| 1 | Error - failed to load or marshal configuration, or a remote config could not be resolved |

## Behavior Details

### Resolved Configuration

The output shows the **resolved** configuration after applying:
- Default values for unset fields
- Merged remote/extended configurations (see [`extends`](../configuration.md#extends)): templates per slot, metadata fields by name, pre-release settings wholesale, the local config always winning
- Default template sources (`builtin:default`)
- Default paths for consignments and history

### YAML vs JSON

- **YAML** (default): Uses lowercase keys matching the config file format
- **JSON** (`--json`): Uses PascalCase keys matching Go struct field names

### Not Initialized

If no configuration file exists, returns an error.

## Related Commands

- [`init`](./init.md) - Initialize shipyard configuration
- [`validate`](./validate.md) - Validate configuration for errors

## See Also

- [Configuration Reference](../configuration.md) - Full configuration file format
