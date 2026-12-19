# Continuous integration

A common setup has two jobs: one that checks each pull request has a consignment, and one that releases from `main` when consignments are pending. Shipyard uses both on itself.

## Install Shipyard

On GitHub Actions, the repository is itself an action that installs the CLI and adds it to `PATH`:

```yaml
- uses: NatoNathan/shipyard@v0.10.0
  with:
    version: v0.10.0 # optional; defaults to the latest release
```

| Input | Default | Use |
| --- | --- | --- |
| `version` | `latest` | Release to install, with or without the leading `v` |
| `github-token` | `${{ github.token }}` | Looks up the latest release and verifies build provenance; needs no extra permissions |

The `version` output holds the version that was installed. The download is checked against the release checksums and its [build provenance](./installation.md#verify-a-release). The action runs on Linux and macOS runners and is available from `v0.10.0`; the ref after `@` selects the action, and `version` selects the CLI, so set both to pin a release. On Windows runners, or on other CI systems, use `npm install -g shipyard-cli` or another [install channel](./installation.md).

## Check pull requests

```yaml
# .github/workflows/consignment.yml
name: Consignment
on: pull_request

permissions:
  contents: read

jobs:
  check:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
        with:
          fetch-depth: 0
      - uses: NatoNathan/shipyard@v0.10.0
      - name: Require a consignment
        run: |
          git diff --name-only --diff-filter=A "origin/${{ github.base_ref }}...HEAD" \
            | grep -q '^\.shipyard/consignments/.*\.md$' \
            || { echo "Add one with: shipyard add"; exit 1; }
      - name: Validate config and consignments
        run: shipyard validate
```

Add path filters or a skip label if documentation-only changes shouldn't need a consignment.

## Release from main

```yaml
# .github/workflows/version.yml
name: Version
on:
  push:
    branches: [main]

permissions:
  contents: write

jobs:
  version:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
        with:
          fetch-depth: 0
      - uses: NatoNathan/shipyard@v0.10.0
      - name: Version if consignments are pending
        run: |
          if shipyard status --json | jq -e 'length > 0' > /dev/null; then
            git config user.name "github-actions[bot]"
            git config user.email "41898282+github-actions[bot]@users.noreply.github.com"
            shipyard version
            git push --follow-tags
          fi
```

::: warning Tags pushed with GITHUB_TOKEN don't trigger workflows
If a tag push should start your release workflow, push with a GitHub App token or a deploy key instead of the default `GITHUB_TOKEN`. Shipyard's own [auto-version workflow](https://github.com/NatoNathan/shipyard/blob/main/.github/workflows/auto-version.yml) does this with a GitHub App. Pin third-party actions to a commit SHA in real workflows.
:::

## Useful flags

| Flag | Use |
| --- | --- |
| `--json` | Machine-readable output from any command |
| `--quiet` | Errors only |
| `--refresh-config` | Refetch remote configs from `extends` instead of using the cache |
| `version --preview` | Show the release without changing anything |
| `version --no-commit` / `--no-tag` | Leave committing or tagging to your own step |

## Remote configuration in CI

If your config [`extends`](../configuration.md#extends) a remote config, every command fetches it. When the `CI` environment variable is set (GitHub Actions, GitLab CI and most others set it) the cache is skipped: sources are always fetched and a failed fetch is an error, never a stale copy. For a private source, pass the token through an environment variable and name it with `auth`:

```yaml
- run: shipyard validate
  env:
    PRIVATE_CONFIG_TOKEN: ${{ secrets.PRIVATE_CONFIG_TOKEN }}
```

Pin a git source to a commit hash, or a URL source with `checksum: sha256:...`, if the pipeline must not follow a moving target.

## Exit codes

| Code | Meaning |
| --- | --- |
| `0` | Success, including read-only commands with nothing pending |
| `1` | Invalid configuration, filesystem or git failure, or another error |
| `2` | A prerelease or snapshot command has no pending consignments, or promotion can't advance |
| `3` | Promotion was requested without prerelease state |

## Container images

For a package with `ecosystem: docker`, Shipyard works out the image tags but never builds or pushes. Run [`shipyard tags`](../reference/tags.md) in the job that builds the image, after `shipyard version` has created the release tag:

```yaml
      - name: Build and push image
        run: |
          tags=$(shipyard tags api-image --image ghcr.io/acme/api | sed 's/^/--tag /')
          docker buildx build --push $tags services/api
```

A prerelease such as `1.3.0-rc.1` only gets its full version tag, so it never moves `latest`. If the package reads its version from git tags, check out with `fetch-depth: 0`.

## Snapshot builds

To publish a build of every pull request, see [Snapshots in CI](./prereleases.md#snapshots-in-ci).
