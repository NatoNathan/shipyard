# Quick start

This walks a single-package repository from nothing to a tagged release. It takes about five minutes. For several packages in one repository, read this first and then [Monorepos](./monorepos.md).

## 1. Initialise

```sh
cd path/to/your/repo
shipyard init
```

`init` detects your packages and their ecosystems, asks a few questions and writes `.shipyard/shipyard.yaml`. Pass `--yes` to accept the defaults. A minimal config for one npm package looks like this:

```yaml
packages:
  - name: my-app
    path: ./
    ecosystem: npm
```

Commit the `.shipyard/` directory.

## 2. Record a change

On your feature branch, after making a change:

```sh
shipyard add --type minor --summary "Add CSV export"
```

This writes a file to `.shipyard/consignments/`. Commit it with your change so it is reviewed in the same pull request. Run `shipyard add` with no flags to be prompted instead. See [Consignment format](../consignment-format.md) for what the file contains.

## 3. See what will be released

```sh
shipyard status
```

`status` lists each package with pending consignments and the version it will move to.

## 4. Release

On your main branch, once the pull requests are merged:

```sh
shipyard version --preview   # check first
shipyard version
git push --follow-tags
```

`version` writes the new version into your manifest (here `package.json`), regenerates the changelog, moves the consignments into the history file, then commits and tags.

## 5. Publish a GitHub release (optional)

```sh
shipyard release
```

`release` creates a GitHub release for the tag `version` made, with notes rendered from the history. It needs a `GITHUB_TOKEN` and the `github` block in your config. See [`shipyard release`](../reference/release.md).

## Next

- [Core concepts](./concepts.md) explains consignments, history and propagation.
- [Continuous integration](./ci.md) automates step 4.
- [Configuration](../configuration.md) lists every option.
