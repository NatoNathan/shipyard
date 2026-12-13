# What is Shipyard?

Shipyard manages semantic versions, changelogs and releases for monorepos and single-package repositories.

Instead of editing version numbers and changelogs by hand, you add a small markdown file, a **consignment**, to each pull request. It says which packages changed and whether the change is a patch, minor or major. When you are ready to release, Shipyard reads the pending consignments, works out the next version of every affected package, writes those versions into your manifests, updates changelogs, and creates a commit and git tags.

## Why consignments

- **The version impact is reviewed with the code.** A reviewer sees `changeType: minor` in the same diff as the change.
- **Releases don't depend on commit message discipline.** Squash merges, messy branches and reverted commits don't change what gets released.
- **Monorepos stay consistent.** Shipyard knows how packages depend on each other and bumps dependents when you ask it to.

## The workflow

1. [`shipyard init`](/reference/init) creates `.shipyard/shipyard.yaml` for your repository.
2. [`shipyard add`](/reference/add) records a consignment for each change.
3. [`shipyard status`](/reference/status) shows what the next release will contain.
4. [`shipyard version`](/reference/version) applies the bumps, updates changelogs, commits and tags.
5. [`shipyard release`](/reference/release) optionally publishes a GitHub release for the new tag.

## A note on names

Shipyard's CLI uses a nautical vocabulary in its help text and aliases: `consign` and `log` for `add`, `sail` and `bump` for `version`. The docs use the plain names. A consignment is a change entry; the history file is the record of past releases.

Next: [install Shipyard](/guide/installation) or jump to the [quick start](/guide/quick-start).
