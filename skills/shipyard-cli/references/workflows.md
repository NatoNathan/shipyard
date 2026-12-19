# Shipyard Workflows

This document describes common workflows and patterns for using Shipyard in different scenarios.

## Table of Contents

1. [Single Package Workflows](#single-package-workflows)
2. [Monorepo Workflows](#monorepo-workflows)
3. [Release Workflows](#release-workflows)
4. [CI/CD Integration](#cicd-integration)
5. [Migration Workflows](#migration-workflows)
6. [Team Workflows](#team-workflows)

## Single Package Workflows

### Basic Single Package Workflow

```bash
# 1. Initialize Shipyard
shipyard init --yes

# 2. Make code changes and add consignment
shipyard add --type minor --summary "Add user authentication"

# 3. Continue development, add more consignments
shipyard add --type patch --summary "Fix login validation bug"

# 4. Check pending changes
shipyard status

# 5. Preview version bump
shipyard version --preview

# 6. Apply version bump
shipyard version

# 7. Push to remote
git push origin main --tags

# 8. Create GitHub release
shipyard release
```

### Feature Branch Workflow

```bash
# 1. Create feature branch
git checkout -b feature/user-auth

# 2. Make changes and create consignments
shipyard add --type minor --summary "Add OAuth2 support"
shipyard add --type patch --summary "Update dependencies"

# 3. Commit consignments
git add .shipyard/consignments/
git commit -m "feat: add OAuth2 support"

# 4. Push feature branch
git push origin feature/user-auth

# 5. Create PR (consignments are reviewed)

# 6. After merge to main, apply version
git checkout main
git pull
shipyard version
git push origin HEAD --tags
```

### Hotfix Workflow

```bash
# 1. Create hotfix branch from production tag
git checkout -b hotfix/security-fix v1.2.3

# 2. Make critical fix
# ... code changes ...

# 3. Create patch consignment
shipyard add --type patch --summary "Fix security vulnerability CVE-2024-1234"

# 4. Apply version (creates v1.2.4)
shipyard version

# 5. Push hotfix
git push origin hotfix/security-fix --tags

# 6. Create release
shipyard release

# 7. Merge back to main
git checkout main
git merge hotfix/security-fix
git push
```

## Monorepo Workflows

### Basic Monorepo Workflow

```bash
# 1. Initialize monorepo
shipyard init
# Select multiple packages during setup

# 2. Add changes affecting single package
shipyard add --package api --type minor --summary "Add new endpoint"

# 3. Add changes affecting multiple packages
shipyard add --package api --package sdk --type major --summary "Breaking API change"

# 4. Check status shows all packages
shipyard status

# 5. Preview version propagation
shipyard version --preview

# 6. Apply versions (handles dependencies)
shipyard version

# 7. Push all tags
git push origin HEAD --tags

# 8. Release packages individually
shipyard release --package api
shipyard release --package sdk
```

### Linked Dependencies Workflow

```yaml
# Configuration: packages/api and packages/sdk are linked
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

```bash
# 1. Change API (minor bump)
shipyard add --package api --type minor --summary "Add new endpoint"

# 2. Preview shows SDK also gets minor bump
shipyard version --preview
# Output:
#   - api: 1.0.0 → 1.1.0 (minor)
#   - sdk: 2.0.0 → 2.1.0 (minor) [propagated]

# 3. Apply versions
shipyard version

# 4. Both packages versioned together
git push origin HEAD --tags
```

### Independent Package Workflow

```bash
# 1. Version only specific package
shipyard add --package web-app --type patch --summary "Fix CSS bug"

# 2. Version only web-app (other packages unchanged)
shipyard version --package web-app

# 3. Other consignments remain for later
shipyard status
# Shows pending consignments for other packages

# 4. Version another package later
shipyard add --package api --type minor --summary "Add endpoint"
shipyard version --package api
```

### Multi-Package Release Workflow

```bash
# 1. Add changes to multiple packages over time
shipyard add --package api --type minor --summary "Add feature A"
shipyard add --package sdk --type minor --summary "Add feature B"
shipyard add --package web --type patch --summary "Fix bug C"

# 2. Check all pending changes
shipyard status

# 3. Version all packages at once
shipyard version

# 4. Selective releases based on priority
git push origin HEAD --tags

# Critical packages first
shipyard release --package api
shipyard release --package sdk

# Less critical later
shipyard release --package web
```

## Release Workflows

### Standard Release Workflow

```bash
# 1. Accumulate changes during development
shipyard add --type minor --summary "Feature 1"
shipyard add --type minor --summary "Feature 2"
shipyard add --type patch --summary "Bug fix"

# 2. When ready to release, check status
shipyard status

# 3. Preview version (highest change type wins)
shipyard version --preview
# Output: 1.0.0 → 1.1.0 (minor)

# 4. Apply version
shipyard version

# 5. Push to remote
git push origin main --tags

# 6. Create GitHub release
shipyard release

# 7. Verify release
# Check GitHub releases page
```

### Pre-release Workflow

Pre-release commands are subcommands of `version`. Stages come from `prerelease.stages` in
`shipyard.yaml` (for example alpha, beta, rc); there is no `--identifier` flag.

```bash
# 1. Pending consignments decide the target (here a minor: 1.2.3 -> 1.3.0)
shipyard version prerelease --package my-api
# Creates: 1.3.0-alpha.1 (lowest-order stage)

# 2. More fixes, same stage: the counter increments, the target stays 1.3.0
shipyard add --package my-api --type patch --summary "Fix alpha issue"
shipyard version prerelease --package my-api
# Creates: 1.3.0-alpha.2

# 3. Advance to the next stage
shipyard version promote --package my-api
# Creates: 1.3.0-beta.1

# 4. Release the stable version
shipyard version --package my-api
# Creates: 1.3.0 (the pre-release's target, not 1.4.0)

# Ad-hoc test build, independent of stages
shipyard version snapshot --package my-api
# Creates: 1.3.0-snapshot.20240315-120000
```

A pre-release sits in front of its target, so `version` releases that target (npm `semver.inc` rule).
Only a pending change bigger than the target moves it, for example a major consignment turns a
`1.3.0-rc.1` target into `2.0.0`. Versions before v0.7.6 skipped past the target.

### Release Candidate Workflow

With stages `rc` only (or after promoting to rc):

```bash
shipyard add --type minor --summary "Feature complete"
shipyard version prerelease          # 1.3.0-rc.1
# deploy and test
shipyard add --type patch --summary "Fix RC1 issues"
shipyard version prerelease          # 1.3.0-rc.2
# when it passes
shipyard version                     # 1.3.0
git push origin HEAD --tags
shipyard release
```

### Draft Release Workflow

```bash
# 1. Version and create draft release
shipyard version
git push origin HEAD --tags

shipyard release --draft

# 2. Manually edit release notes on GitHub
# Add screenshots, videos, etc.

# 3. Publish when ready via GitHub UI
```

## CI/CD Integration

### GitHub Actions - Installing Shipyard

`NatoNathan/shipyard` is a GitHub Action (from `v0.10.0`) that installs the CLI on Linux and macOS
runners, verifies the checksum and build provenance, and adds it to `PATH`. Inputs: `version`
(default `latest`; accepts `v0.10.0` or `0.10.0`) and `github-token` (default `github.token`).
Output: `version`. On Windows runners use `npm install -g shipyard-cli`.

### GitHub Actions - Basic

Things these examples rely on: the runner needs the `shipyard` binary, a full checkout with tags
(`fetch-depth: 0`), a git identity for the version commit, `contents: write` to push, and
`github.owner`/`github.repo` in `shipyard.yaml` for `shipyard release`. If branch protection blocks
pushes from Actions, use a GitHub App token instead of `GITHUB_TOKEN`.

```yaml
name: Release

on:
  push:
    branches: [main]

permissions:
  contents: write

jobs:
  release:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
        with:
          fetch-depth: 0

      - name: Install shipyard
        uses: NatoNathan/shipyard@v0.10.0

      - name: Check for pending consignments
        id: check
        run: |
          if ls .shipyard/consignments/*.md >/dev/null 2>&1; then
            echo "has_consignments=true" >> "$GITHUB_OUTPUT"
          fi

      - name: Apply versions
        if: steps.check.outputs.has_consignments == 'true'
        run: |
          git config user.name "github-actions[bot]"
          git config user.email "41898282+github-actions[bot]@users.noreply.github.com"
          shipyard version

      - name: Push commit and tags
        if: steps.check.outputs.has_consignments == 'true'
        run: git push --atomic origin HEAD $(git tag --points-at HEAD | sed 's#^#refs/tags/#')

      - name: Create releases
        if: steps.check.outputs.has_consignments == 'true'
        env:
          GITHUB_TOKEN: ${{ secrets.GITHUB_TOKEN }}
        run: |
          # Each tag on the version commit maps to one package in history.json
          for tag in $(git tag --points-at HEAD); do
            pkg=$(jq -r --arg t "$tag" '.[] | select(.tag == $t) | .package' .shipyard/history.json)
            shipyard release --package "$pkg" --tag "$tag"
          done
```

Don't use `shipyard status` to find what to release after `version`: once consignments are
processed it has nothing pending.

### GitHub Actions - With Validation

```yaml
name: CI

on:
  pull_request:
    branches: [main]

jobs:
  validate:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
        with:
          fetch-depth: 0

      - name: Install shipyard
        uses: NatoNathan/shipyard@v0.10.0

      - name: Validate Shipyard configuration and consignments
        run: shipyard validate

      - name: Check consignment required
        env:
          BASE: origin/${{ github.base_ref }}
        run: |
          # Code changed (not just docs) but this PR adds no consignment?
          if git diff --name-only "$BASE"...HEAD | grep -qv '^docs/'; then
            if [ -z "$(git diff --name-only --diff-filter=A "$BASE"...HEAD -- .shipyard/consignments/)" ]; then
              echo "Error: Code changes require a consignment (shipyard add)"
              exit 1
            fi
          fi

      - name: Preview version changes
        run: shipyard version --preview
```

### GitHub Actions - Monorepo

Same setup as the basic example; `--package` limits which consignments are processed.

```yaml
name: Release Monorepo

on:
  workflow_dispatch:
    inputs:
      packages:
        description: 'Packages to release (space-separated, empty for all)'
        required: false
        default: ''

permissions:
  contents: write

jobs:
  release:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
        with:
          fetch-depth: 0

      - name: Install shipyard
        uses: NatoNathan/shipyard@v0.10.0

      - name: Apply versions
        env:
          PACKAGES: ${{ inputs.packages }}
        run: |
          git config user.name "github-actions[bot]"
          git config user.email "41898282+github-actions[bot]@users.noreply.github.com"
          args=()
          for pkg in $PACKAGES; do args+=(--package "$pkg"); done
          shipyard version "${args[@]}"

      - name: Push commit and tags
        run: git push --atomic origin HEAD $(git tag --points-at HEAD | sed 's#^#refs/tags/#')

      - name: Create releases
        env:
          GITHUB_TOKEN: ${{ secrets.GITHUB_TOKEN }}
        run: |
          for tag in $(git tag --points-at HEAD); do
            pkg=$(jq -r --arg t "$tag" '.[] | select(.tag == $t) | .package' .shipyard/history.json)
            shipyard release --package "$pkg" --tag "$tag"
          done
```

The `inputs.packages` value goes through an environment variable, not straight into the script, so
a crafted input can't inject shell.

### GitLab CI

```yaml
stages:
  - validate
  - release

validate:
  stage: validate
  script:
    - shipyard validate
    - shipyard version --preview
  rules:
    - if: $CI_PIPELINE_SOURCE == "merge_request_event"

release:
  stage: release
  script:
    - git config user.name "GitLab CI"
    - git config user.email "ci@gitlab.com"
    - shipyard version
    - git push origin HEAD --tags
    - |
      for pkg in $(shipyard status --json | jq -r '.packages[].name'); do
        shipyard release --package $pkg
      done
  rules:
    - if: $CI_COMMIT_BRANCH == $CI_DEFAULT_BRANCH
  only:
    - main
```

## Migration Workflows

### From Manual Versioning

```bash
# 1. Initialize Shipyard
shipyard init

# 2. Convert existing CHANGELOG.md (see history-conversion.md)
./examples/convert-changelog.sh CHANGELOG.md > .shipyard/history.json

# 3. Verify conversion
shipyard validate

# 4. Start using Shipyard for new changes
shipyard add --type minor --summary "First Shipyard-managed change"

# 5. Continue with normal workflow
shipyard version
```

### From Conventional Commits

```bash
# 1. Initialize Shipyard
shipyard init

# 2. Extract history from git commits
./examples/convert-changelog.sh --from-git v1.0.0..HEAD > .shipyard/history.json

# 3. Validate
shipyard validate

# 4. Continue development with consignments
shipyard add --type minor --summary "New feature"
```

### From Lerna/Changesets

```bash
# 1. Initialize Shipyard
shipyard init

# 2. Convert existing changesets to consignments
# For each changeset file:
for file in .changeset/*.md; do
  # Parse changeset format
  # Extract package, type, summary
  # Create equivalent consignment
  shipyard add --package $pkg --type $type --summary "$summary"
done

# 3. Remove old changeset files
rm -rf .changeset/

# 4. Update CI/CD to use Shipyard
# Replace lerna/changesets commands with shipyard
```

## Team Workflows

### PR Review Workflow

```bash
# Developer creates feature
git checkout -b feature/new-api

# Make changes
# ...

# Create consignment
shipyard add --package api --type minor --summary "Add new API endpoint"

# Commit everything
git add .
git commit -m "feat: add new API endpoint"
git push origin feature/new-api

# Create PR
# Reviewers can see:
# 1. Code changes
# 2. Consignment (documents the change)
# 3. Version impact (via shipyard version --preview)

# After approval and merge
git checkout main
git pull
shipyard version
git push origin HEAD --tags
```

### Release Manager Workflow

```bash
# Weekly release process

# 1. Review accumulated consignments
shipyard status

# 2. Check for any issues
shipyard validate

# 3. Preview version changes
shipyard version --preview

# 4. If OK, apply versions
shipyard version

# 5. Review changes before pushing
git log -1 --stat
git tag

# 6. Push to remote
git push origin main --tags

# 7. Create releases
for pkg in api sdk web; do
  shipyard release --package $pkg
done

# 8. Announce releases
# Send team notification with release notes
```

### Distributed Team Workflow

```bash
# Team members in different timezones

# Team member 1 (morning)
shipyard add --package api --type minor --summary "Add feature A"
git add .shipyard/consignments/
git commit -m "feat: add feature A"
git push

# Team member 2 (afternoon)
git pull
shipyard add --package sdk --type minor --summary "Add feature B"
git add .shipyard/consignments/
git commit -m "feat: add feature B"
git push

# Team member 3 (evening)
git pull
shipyard add --package web --type patch --summary "Fix bug C"
git add .shipyard/consignments/
git commit -m "fix: fix bug C"
git push

# Release manager (next day)
git pull
shipyard status  # See all accumulated changes
shipyard version # Version all packages
git push origin HEAD --tags
```

## Best Practices

### Consignment Creation

- Create consignments as changes are made (not at release time)
- One consignment per logical change
- Use descriptive summaries
- Include metadata (author, issue links)
- Commit consignments with code changes

### Version Application

- Preview before applying (`--preview`)
- Validate configuration first
- Check status regularly
- Apply versions when ready to release
- Push tags immediately after versioning

### Release Process

- Version all packages together (monorepo)
- Release critical packages first
- Use draft releases for manual editing
- Test pre-releases before promoting
- Automate with CI/CD where possible

### Team Coordination

- Review consignments in PRs
- Discuss change types in code review
- Schedule regular release cycles
- Document release process
- Use metadata for traceability

### CI/CD Integration

- Validate on every PR
- Require consignments for code changes
- Automate version application
- Create releases automatically
- Notify team of releases
