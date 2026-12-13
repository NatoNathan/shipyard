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
| `docker` | `ARG <versionArg>=` and the `org.opencontainers.image.version` label in the Dockerfile, else git tags | The same lines, if present |
| `terraform` / `opentofu` | Git tags | Nothing: the tag is the version |
| `custom` | The files in `custom.files`, located by regex, else git tags | The same files |

Shipyard edits these files in place with targeted replacements, so comments and formatting are kept.

## Tag-only packages

Any ecosystem can read its version from git tags instead of files. Set `versionFiles` to `tag-only` to skip file updates and only create tags:

```yaml
packages:
  - name: my-lib
    path: ./
    ecosystem: go
    versionFiles:
      - tag-only
```

The current version is the highest tag matching the package's tag template. If a version file still exists and disagrees with that tag, Shipyard stops and shows both. In a monorepo, each tag-based package needs its own tag pattern, such as `{{ .Package }}/v{{ .Version }}`. Fetch tags in CI (`fetch-depth: 0`).

## Docker, Terraform and custom

Docker images, Terraform/OpenTofu modules and custom regex version files, plus `extraFiles` for any package, are configured as described in [the configuration reference](../configuration.md#docker). Use [`shipyard tags`](./tags.md) to get the image tags for a build step.
