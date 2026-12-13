# Ecosystems

The `ecosystem` of a package tells Shipyard where its version lives. If you leave it out, `shipyard init` detects it from the files in the package's `path`.

| Ecosystem | Reads the version from | Writes the new version to |
| --- | --- | --- |
| `go` | `version.go` (`const Version = "X.Y.Z"`), then a `// version: X.Y.Z` comment in `go.mod` | Whichever of those files exist |
| `npm` | `package.json` `version` | `package.json` |
| `python` | `pyproject.toml` (`[project]` or `[tool.poetry]`), then `__version__.py`, then `setup.py` | Whichever of those files exist |
| `helm` | `Chart.yaml` `version` | `version`, and `appVersion` if the chart has one |
| `cargo` | `Cargo.toml` `[package]` `version` | The `[package]` section only, so dependency versions are untouched |
| `deno` | `deno.json`, then `deno.jsonc` | The same file |

Shipyard edits these files in place with targeted replacements, so comments and formatting are kept.

## Tag-only packages

Go modules are usually versioned by git tag alone. Set `versionFiles` to `tag-only` to skip file updates and only create tags:

```yaml
packages:
  - name: my-lib
    path: ./
    ecosystem: go
    versionFiles:
      - tag-only
```

## More ecosystems

Docker images, Terraform modules and custom regex-based version files are in progress. This page will cover them once they are released; until then, the [changelog](../changelog.md) is the place to check.
