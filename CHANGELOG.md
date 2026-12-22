# Changelog

All notable changes to this project will be documented in this file.

## [0.10.1] - 2026-12-22
**Package**: shipyard

### Bug Fixes
- Bump Go dependencies: go-git 5.19.5, mapstructure 2.5.0, goldmark 1.8.8

## [0.10.0] - 2026-12-19
**Package**: shipyard

### Features
- Add a GitHub Action (NatoNathan/shipyard) that installs the Shipyard CLI on Linux and macOS runners, verified by checksum and build provenance

## [0.9.0] - 2026-12-19
**Package**: shipyard

### Features
- Resolve remote configuration from extends: fetch, cache and merge remote configs (templates, metadata, prerelease) beneath the local config, with --refresh-config, config show --local and origins, and validate refetching
- Git template sources (`git:<repo>#<path>@<ref>`) now accept tags and full commit hashes as refs, plus scheme-less host shorthand such as `github.com/org/repo`. Remote fetching moves into a new internal package.

## [0.8.3] - 2026-12-19
**Package**: shipyard

### Bug Fixes
- Harden against untrusted input: require https for remote templates, strip terminal control sequences from consignment text in CLI output, and verify build provenance in upgrade and install.sh

## [0.8.2] - 2026-12-14
**Package**: shipyard

### Bug Fixes
- Bump Go dependencies: bubbletea 1.3.11, bubbles 1.0.1, lipgloss 1.1.1, huh 1.0.1, pflag 1.1.0, goldmark 1.8.7, flock 0.13.2

## [0.8.1] - 2026-12-13
**Package**: shipyard

### Bug Fixes
- Write metadata field defaults into consignments, and keep commas in --metadata values (lists and JSON maps no longer need CSV quoting)

## [0.8.0] - 2026-12-13
**Package**: shipyard

### Features
- Add docker, terraform/opentofu and custom ecosystems, extraFiles on any package, tag-only for every ecosystem, and a tags command for image tags

### Bug Fixes
- Keep history and prerelease lock files in the user cache directory so they never appear as untracked files in repositories

## [0.7.7] - 2026-12-13
**Package**: shipyard

### Bug Fixes
- Fix Helm appDependency being ignored, CRLF consignments, release commits sweeping in pre-staged files, version --package wiping other packages' prerelease state, invalid consignments being silently skipped, and prerelease/snapshot tag collisions; init now ignores .lock files

## [0.7.6] - 2026-12-13
**Package**: shipyard

### Bug Fixes
- Fix version calculation bugs: repeated prerelease runs no longer re-bump the target, packages bumped through dependencies get history and changelog entries, monorepo tag collisions fail clearly and init picks a per-package tag template, a missing changelog template no longer crashes version, and Cargo updates leave rust-version alone

## [0.7.5] - 2026-12-13
**Package**: shipyard

### Bug Fixes
- Harden the release pipeline: pin release container images by digest, reject malformed release versions, and stop passing the version through a shell when uploading release assets.

## [0.7.4] - 2026-12-13
**Package**: shipyard

### Bug Fixes
- Release archives and Docker images now carry GitHub build provenance attestations, verifiable with `gh attestation verify`. The release workflow builds once, attests those exact files, then publishes them.

## [0.7.3] - 2026-12-13
**Package**: shipyard

### Bug Fixes
- Security hardening: reject consignment IDs that could escape the consignments directory (path traversal that could delete files during `shipyard version`), require package paths to stay inside the project root, refuse to send template auth tokens over plain HTTP, fix a nil-pointer crash in `shipyard version` when no changelog template is configured, and update Go to 1.26.12 and go-git/x/net/x/crypto to fix known vulnerabilities.

## [0.7.2] - 2026-07-04
**Package**: shipyard

### Bug Fixes
- Fix release publishing authentication

## [0.7.1] - 2026-06-27
**Package**: shipyard

### Bug Fixes
- Fix release pipeline: npm OIDC trusted publishing, Homebrew token scope, Snyk CLI CI job

## [0.7.0] - 2026-06-27
**Package**: shipyard

### Features
- Enrich changelog template context with package and version fields

## [0.6.1] - 2026-06-27
**Package**: shipyard

### Bug Fixes
- Consolidate release automation around the Dagger pipeline

## [0.6.0] - 2026-02-12
**Package**: shipyard

### Features
- Add Helm appDependency support for syncing appVersion to dependency package versions

### Bug Fixes
- Update shipyard-cli skill documentation with Helm appDependency feature

## [0.5.0] - 2026-02-07
**Package**: shipyard

### Features
- Add Shipyard CLI skill for AI agents

Created comprehensive skill to teach AI agents (Claude Code, Cursor, etc.) how to use Shipyard for semantic versioning and release management.

## Structure

- SKILL.md: Core workflow and concepts (~1,800 words)
- references/: Detailed documentation loaded as needed
  - commands.md: All 14 commands reference
  - configuration.md: shipyard.yaml deep dive
  - workflows.md: Patterns and CI/CD integration
  - templates.md: Template system docs
  - history-conversion.md: Changelog migration guidance

## Philosophy

Provides context and patterns rather than scripts. Agents use this knowledge to customize solutions for users' specific needs.

## Features

- Strong trigger phrases for automatic skill loading
- Progressive disclosure (lean core, detailed references)
- Comprehensive command coverage
- Multi-ecosystem support documentation
- Workflow patterns for monorepos and single packages
- CI/CD integration examples
- History conversion strategies

Compatible with vercel-labs/skills protocol for installation across 35+ AI agents.

## [0.4.0] - 2026-02-07
**Package**: shipyard

### Features
- Address 30 review findings across correctness, UX, and code quality
- Add color and table rendering to CLI output
- Auto-select package for single-package repos in add command
- Add custom styled help output with lipgloss and descriptive usage syntax for all commands

## [0.3.0] - 2026-02-03
**Package**: shipyard

### Features
- Add self-upgrade command with automatic installation detection

## Overview

Implements `shipyard upgrade` command that automatically detects how shipyard was installed and uses the appropriate upgrade strategy to update to the latest version.

## Features

- **Automatic detection** of installation method (Homebrew, npm, Go install, script/manual, Docker)
- **Interactive confirmation** with animated spinners for visual feedback
- **Dry-run mode** (`--dry-run`) to preview upgrade without executing
- **Force upgrade** (`--force`) to reinstall even if already on latest version
- **Non-interactive mode** (`--yes`) to skip confirmation prompts
- **GitHub API integration** with rate limit handling and optional authentication
- **SHA256 checksum verification** for script installations
- **Atomic binary replacement** to prevent corruption during upgrades

## Implementation

### New Components

- `internal/upgrade/types.go` - Core types for upgrade system
- `internal/upgrade/detector.go` - Installation method detection
- `internal/upgrade/github.go` - GitHub API client for release fetching
- `internal/upgrade/upgrader.go` - Upgrade strategies for each installation method
- `internal/commands/upgrade.go` - Main upgrade command

### Upgrade Strategies

- **HomebrewUpgrader**: Uses `brew upgrade natonathan/tap/shipyard`
- **NPMUpgrader**: Uses `npm update -g shipyard-cli`
- **GoUpgrader**: Uses `go install github.com/NatoNathan/shipyard/cmd/shipyard@{version}`
- **ScriptUpgrader**: Downloads binary, verifies checksum, performs atomic replacement
- **Docker**: Detects but guides user to pull new image manually

### Error Handling

- Added `UpgradeError` and `NetworkError` types to `internal/errors/errors.go`
- Clear error messages with actionable recovery suggestions
- Graceful handling of rate limits, network failures, and permission issues

### Testing

- **56 test functions** across 4 test files
- Unit tests for detector, GitHub client, and upgraders
- Contract tests for CLI interface and flags
- Mock HTTP servers for GitHub API testing
- Comprehensive edge case coverage

## Usage

```bash
# Upgrade with confirmation
shipyard upgrade

# Upgrade without confirmation
shipyard upgrade --yes

# Show what would change
shipyard upgrade --dry-run

# Force reinstall
shipyard upgrade --force
```

## Documentation

- Updated README.md with "Upgrading Shipyard" section
- Command help text with examples
- Installation method detection documented

### Bug Fixes
- Fix linting configuration and resolve all lint issues
- Fix changelog version ordering to show newest first

## [0.2.0] - 2026-02-03
**Package**: shipyard

### Features
- Placeholder for accidentally published version to npm

## [0.1.0] - 2026-02-02
**Package**: shipyard

### Features
- Added repository initialization with shipyard init command

Implemented the init command to bootstrap Shipyard in any repository. Supports both single-repo and monorepo configurations with interactive prompts.

## Features

- Interactive setup wizard with package detection
- Automatic ecosystem detection (Go, NPM, Python, Docker)
- Monorepo vs single-repo selection
- Remote configuration support
- Default template initialization
- Creates .shipyard/ directory structure

## Commands

- shipyard init - Interactive initialization
- shipyard init --remote <url> - Initialize from remote config

## Details

- Detects existing package.json, go.mod, pyproject.toml
- Creates shipyard.yaml configuration file
- Sets up consignments and history directories
- Validates configuration on creation
- Added consignment management with shipyard add command

Implemented the add command for creating change notes (consignments) as markdown files with YAML frontmatter.

## Features

- Interactive mode with prompts for package, type, and summary
- Non-interactive mode with flags for automation
- Multi-package support for changes affecting multiple components
- Custom metadata support (author, issue, etc.)
- Automatic ID and timestamp generation
- Editor integration for detailed summaries

## File Format

- YAML frontmatter with id, timestamp, packages, changeType
- Markdown body for change description
- Stored in .shipyard/consignments/
- Unique ID format: YYYYMMDD-HHMMSS-random6

## Validation

- Package name validation against config
- Change type validation (patch, minor, major)
- Summary required and non-empty
- Added status command for viewing pending changes

Implemented the status command to preview pending consignments and calculated version bumps before applying them.

## Features

- Lists all pending consignments grouped by package
- Shows current version and proposed new version for each package
- Displays change type (patch, minor, major) for each consignment
- Interactive table view with color-coded change types
- JSON output mode for automation
- Package filtering support

## Output

- Package name and current version
- Proposed version bump with semantic versioning
- List of pending consignments with summaries
- Change type indicators (🔴 major, 🟡 minor, 🟢 patch)
- Total count of changes per package

## Use Cases

- Review changes before version bump
- Verify correct change types
- Check version propagation effects
- Generate status reports for CI/CD
- Added version command for applying semantic version bumps

Implemented the version command to calculate and apply version bumps based on pending consignments.

## Features

- Automatic semantic version calculation from consignments
- Dependency-aware version propagation
- Updates version files across all affected packages
- Generates changelog entries
- Archives processed consignments to history before committing
- Deletes processed consignment files before committing
- Creates git commit with all changes (versions, changelogs, history, deletions)
- Creates git tags for each version
- Dry-run mode with --preview flag

## Version Bumping

- Patch: x.y.Z increments (bug fixes)
- Minor: x.Y.0 increments (new features)
- Major: X.0.0 increments (breaking changes)
- Highest change type wins per package

## Operation Order

1. Reads pending consignments from .shipyard/consignments/
2. Calculates version bumps for each package (including dependency propagation)
3. Updates version files in ecosystem-specific formats
4. Generates changelogs using configured templates
5. Archives processed consignments to history.json
6. Deletes processed consignment files
7. Stages all changes (versions, changelogs, history.json, deleted consignments)
8. Creates git commit with detailed message
9. Creates annotated git tags for each package

## Git Integration

- Creates annotated tags (e.g., v1.2.3 or core-v1.2.3)
- Commits all version-related changes atomically
- Includes history archival and consignment cleanup in commit
- Preserves git history with detailed messages

## Safety

- Preview mode shows changes without applying
- Validates all consignments before processing
- Atomic operations with rollback on failure
- Warns about uncommitted changes
- No-commit and no-tag flags for incremental workflows
- Added release-notes command for changelog generation

Implemented the release-notes command to generate formatted release notes from version history.

## Features

- Generates release notes from archived consignments
- Template-based formatting with customization
- Multiple output formats (markdown, JSON)
- Package-specific or repository-wide notes
- Version filtering and date ranges
- GitHub release integration (optional)

## Output Options

- Print to stdout for display
- Write to file for documentation
- Publish to GitHub releases API
- Multiple format support

## Template Support

- Default built-in template
- Custom templates via configuration
- Access to full consignment metadata
- Group by change type or package
- Custom formatting with Go templates

## GitHub Integration

- Automatic release creation
- Markdown formatting for GitHub
- Attachment support
- Draft and prerelease options
- Added monorepo support with dependency graph management

Implemented comprehensive monorepo support with dependency tracking and topological ordering.

## Features

- Multiple package management in single repository
- Dependency graph construction and validation
- Cycle detection with detailed error reporting
- Topological sorting for correct build order
- Package-specific version tracking
- Independent or linked versioning strategies

## Dependency Strategies

- **fixed**: Pin to specific version (e.g., 1.2.3)
- **linked**: Follow parent package version exactly
- **independent**: Version independently

## Graph Operations

- Build dependency graph from configuration
- Detect circular dependencies
- Compute topological sort for processing order
- Find strongly connected components (Tarjan algorithm)
- Cache graph for performance

## Validation

- Validates package references exist
- Prevents circular dependencies
- Checks version strategy compatibility
- Reports detailed error locations
- Added version propagation for dependency-aware versioning

Implemented automatic version propagation through dependency chains.

## Features

- Automatic version bumps for dependent packages
- Cascade propagation through dependency chains
- Strategy-aware propagation (linked vs fixed vs independent)
- Conflict detection and resolution
- Minimum version calculation across multiple dependencies
- Direct vs transitive dependency handling

## Propagation Rules

- **Linked dependencies**: Always match parent version
- **Fixed dependencies**: Update when parent changes
- **Independent**: No automatic propagation
- Multiple sources: Highest version wins

## Conflict Resolution

- Detects incompatible version requirements
- Reports conflict chains with full path
- Suggests resolution strategies
- Validates propagation results

## Use Cases

- Shared library updates propagate to consumers
- Breaking changes cascade appropriately
- Internal dependencies stay synchronized
- Prevent version skew in monorepos
- Added template system for customizable output formats

Implemented flexible template system for changelogs and release notes with built-in and custom template support.

## Features

- Go template-based rendering engine
- Built-in default templates for common formats
- Custom template support via files or remote URLs
- Template validation and error reporting
- Rich template functions for formatting
- Access to full consignment metadata

## Built-in Templates

- **builtin:default** - Standard changelog format
- **builtin:github** - GitHub-optimized markdown
- **builtin:keepachangelog** - Keep a Changelog format
- Customizable tag name format

## Custom Templates

- Load from local files
- Load from remote URLs (Git, HTTP)
- Inline templates in configuration
- Template inheritance and includes

## Template Data

- Package information (name, version, ecosystem)
- Consignment list with metadata
- Version history
- Timestamp and date functions
- Custom metadata access

## Functions

- String manipulation (upper, lower, title, trim)
- Date formatting
- Collection operations (join, range, filter)
- Markdown rendering
- Added multi-ecosystem support for Go, NPM, Python, Helm, and Cargo

Implemented ecosystem-specific version file handling for multiple programming languages and platforms.

## Supported Ecosystems

### Go
- Version file: version.go or any .go file
- Format: const Version = "X.Y.Z"
- Module-aware updates

### NPM
- Version file: package.json
- Format: "version": "X.Y.Z"
- Preserves JSON formatting and other fields

### Python
- Multiple file support:
  - pyproject.toml: version = "X.Y.Z"
  - setup.py: version="X.Y.Z"
  - __version__.py: __version__ = "X.Y.Z"
- PEP 440 compliant versioning

### Helm
- Version file: Chart.yaml
- Format: version: X.Y.Z
- Updates both version and appVersion fields
- Preserves chart metadata

### Cargo (Rust)
- Version file: Cargo.toml
- Format: version = "X.Y.Z"
- Preserves TOML structure and dependencies

## Features

- Automatic ecosystem detection
- Custom version file paths
- Multiple version files per package
- Preserves file formatting
- Validates version format per ecosystem
- Idempotent updates
- GetVersionFiles() returns relative paths for correct staging
- Comprehensive test coverage for all ecosystems
- Added configuration system with local and remote config support

Implemented flexible configuration system with local files and remote config loading.

## Configuration File

- Default: .shipyard/shipyard.yaml
- YAML format with full schema validation
- Package definitions with dependencies
- Template configuration
- GitHub integration settings

## Remote Configuration

- Load configuration from Git repositories
- Load from HTTP/HTTPS URLs
- Configuration inheritance and overrides
- Local config overrides remote config
- Caching for performance

## Configuration Schema

### Packages
- name: Package identifier
- path: Package directory path
- ecosystem: Language/platform type
- dependencies: Package dependency list with strategies

### Templates
- changelog: Changelog template source
- tagName: Git tag format template
- releaseNotes: Release notes template

### Paths
- consignments: Pending changes directory
- history: Archived changes file

### GitHub Integration
- enabled: Enable/disable GitHub features
- owner: Repository owner
- repo: Repository name

## Validation

- Schema validation on load
- Package reference validation
- Dependency cycle detection
- Template source validation
- Path existence checks
