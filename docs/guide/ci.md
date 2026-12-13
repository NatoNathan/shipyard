# Continuous integration

A common setup has two jobs: one that checks each pull request has a consignment, and one that releases from `main` when consignments are pending. Shipyard uses both on itself.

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
      - run: npm install -g shipyard-cli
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
      - run: npm install -g shipyard-cli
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
| `version --preview` | Show the release without changing anything |
| `version --no-commit` / `--no-tag` | Leave committing or tagging to your own step |

## Exit codes

| Code | Meaning |
| --- | --- |
| `0` | Success, including read-only commands with nothing pending |
| `1` | Invalid configuration, filesystem or git failure, or another error |
| `2` | A prerelease or snapshot command has no pending consignments, or promotion can't advance |
| `3` | Promotion was requested without prerelease state |

## Snapshot builds

To publish a build of every pull request, see [Snapshots in CI](/guide/prereleases#snapshots-in-ci).
