# Shipyard

> Chart your project's version journey - manage cargo (changes), navigate to new ports (versions), and maintain your ship's log

[![CI](https://github.com/NatoNathan/shipyard/actions/workflows/ci.yml/badge.svg)](https://github.com/NatoNathan/shipyard/actions/workflows/ci.yml)
[![CodeRabbit Pull Request Reviews](https://img.shields.io/coderabbit/prs/github/NatoNathan/shipyard?utm_source=oss&utm_medium=github&utm_campaign=NatoNathan%2Fshipyard&labelColor=171717&color=FF570A&link=https%3A%2F%2Fcoderabbit.ai&label=CodeRabbit+Reviews)](https://coderabbit.ai)
[![Release](https://img.shields.io/github/v/release/natonathan/shipyard)](https://github.com/natonathan/shipyard/releases)
[![codecov](https://codecov.io/gh/NatoNathan/shipyard/graph/badge.svg)](https://codecov.io/gh/NatoNathan/shipyard)
[![npm](https://img.shields.io/npm/v/shipyard-cli?label=npm&logo=npm)](https://www.npmjs.com/package/shipyard-cli)
[![Docker](https://img.shields.io/badge/docker-ghcr.io-blue?logo=docker)](https://github.com/NatoNathan/shipyard/pkgs/container/shipyard)
[![Go Report](https://img.shields.io/badge/go%20report-A+-brightgreen.svg?style=flat)](https://goreportcard.com/report/github.com/natonathan/shipyard)
[![License](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

## What is Shipyard?

Shipyard automates semantic versioning, changelogs, and releases for monorepos and single-package repositories. Add a short Markdown note (a *consignment*) to each pull request. Shipyard uses those notes to calculate package versions, update changelogs, and create Git tags.

[![Watch the Shipyard overview, from pull request to release (1 minute 26 seconds)](docs/public/shipyard.jpg)](docs/public/shipyard.mp4)

**[Watch the overview (1:26)](docs/public/shipyard.mp4)** · [English captions](docs/public/shipyard.vtt) · [Quick start](docs/guide/quick-start.md)

### Workflow Overview

```
┌─────────────┐      ┌─────────────┐      ┌─────────────┐      ┌─────────────┐
│  shipyard   │─────▶│  shipyard   │─────▶│  shipyard   │─────▶│  shipyard   │
│     add     │      │   status    │      │   version   │      │release-notes│
└─────────────┘      └─────────────┘      └─────────────┘      └─────────────┘
Log cargo in the     Check cargo and      Sail to the next     Tell the tale of
ship's manifest      chart your course    port                 your voyage
```

## Key Features

- **🎯 Semantic Versioning** - Automatic version calculation based on change types (major/minor/patch)
- **📦 Monorepo Support** - Manage multiple packages with inter-package dependencies
- **🔗 Version Propagation** - Linked dependencies automatically propagate version changes
- **📝 Markdown Consignments** - Track cargo (changes) as reviewable markdown manifests in PRs
- **🎨 Custom Templates** - Format changelogs, Git tags, commit messages, and release notes
- **Custom Metadata** - Validate ticket IDs and team names, then filter release notes by team
- **🌐 Remote Config** - Share templates, metadata fields and pre-release settings across repositories with `extends` (URL, git or file; cached, pinnable, optional token auth)
- **🐙 GitHub Integration** - Optional automated GitHub release creation
- **🚀 Multi-Ecosystem** - Supports Go, npm, Python, Helm, Cargo (Rust), Deno, Docker, Terraform/OpenTofu, and custom version files

## Quick Start

### Installation

**Quick Install (macOS/Linux)**:
```bash
curl -sSL https://raw.githubusercontent.com/natonathan/shipyard/main/install.sh | sh
```

This script automatically detects your platform, downloads the latest release, verifies checksums, and installs to `/usr/local/bin/shipyard`.

**Custom installation directory**:
```bash
curl -sSL https://raw.githubusercontent.com/natonathan/shipyard/main/install.sh | INSTALL_DIR=~/.local/bin sh
```

---

**GitHub Actions (Linux/macOS runners)**:
```yaml
- uses: NatoNathan/shipyard@v0.10.0
```

---

**Homebrew (macOS/Linux)**:
```bash
brew install natonathan/tap/shipyard
```

---

**npm (Cross-platform)**:
```bash
# Global install
npm install -g shipyard-cli

# Or use without installing
npx shipyard-cli [command]
```

**Note**: The npm package downloads the platform-specific binary automatically on installation.

---

**Go Install (Developers)**:
```bash
go install github.com/natonathan/shipyard/cmd/shipyard@latest
```

---

**Docker (Containerized)**:
```bash
# Pull the image
docker pull ghcr.io/natonathan/shipyard:latest

# Run commands
docker run --rm -v $(pwd):/workspace -w /workspace ghcr.io/natonathan/shipyard:latest [command]

# Example: Check version
docker run --rm ghcr.io/natonathan/shipyard:latest --version
```

**Available tags**: `latest`, `v1.2.3`, `1.2.3`
**Platforms**: `linux/amd64`, `linux/arm64`

---

**Direct Binary Download (Manual)**:
```bash
SHIPYARD_VERSION=v0.6.0 # Set this to the release you want from the releases page

# macOS (Apple Silicon)
curl -LO https://github.com/natonathan/shipyard/releases/download/${SHIPYARD_VERSION}/shipyard_${SHIPYARD_VERSION}_darwin_arm64.tar.gz
tar -xzf shipyard_${SHIPYARD_VERSION}_darwin_arm64.tar.gz
chmod +x shipyard
sudo mv shipyard /usr/local/bin/shipyard

# macOS (Intel)
curl -LO https://github.com/natonathan/shipyard/releases/download/${SHIPYARD_VERSION}/shipyard_${SHIPYARD_VERSION}_darwin_amd64.tar.gz
tar -xzf shipyard_${SHIPYARD_VERSION}_darwin_amd64.tar.gz
chmod +x shipyard
sudo mv shipyard /usr/local/bin/shipyard

# Linux (x86_64)
curl -LO https://github.com/natonathan/shipyard/releases/download/${SHIPYARD_VERSION}/shipyard_${SHIPYARD_VERSION}_linux_amd64.tar.gz
tar -xzf shipyard_${SHIPYARD_VERSION}_linux_amd64.tar.gz
chmod +x shipyard
sudo mv shipyard /usr/local/bin/shipyard

# Linux (ARM64)
curl -LO https://github.com/natonathan/shipyard/releases/download/${SHIPYARD_VERSION}/shipyard_${SHIPYARD_VERSION}_linux_arm64.tar.gz
tar -xzf shipyard_${SHIPYARD_VERSION}_linux_arm64.tar.gz
chmod +x shipyard
sudo mv shipyard /usr/local/bin/shipyard

# Windows (PowerShell)
$env:SHIPYARD_VERSION = "v0.6.0" # Set this to the release you want
Invoke-WebRequest -Uri "https://github.com/natonathan/shipyard/releases/download/$env:SHIPYARD_VERSION/shipyard_$env:SHIPYARD_VERSION_windows_amd64.zip" -OutFile "shipyard.zip"
Expand-Archive -Path shipyard.zip -DestinationPath .
Move-Item -Path shipyard.exe -Destination "C:\Program Files\shipyard\shipyard.exe"
```

Choose the version from the [releases page](https://github.com/natonathan/shipyard/releases/latest).

**Verifying a download**: release archives and Docker images include
[GitHub build provenance attestations](https://docs.github.com/en/actions/security-guides/using-artifact-attestations-to-establish-provenance-for-builds)
(v0.7.4 and later; older releases have none). They prove the file was built by this
repository's release workflow from the tagged commit:

```bash
gh attestation verify shipyard_${SHIPYARD_VERSION}_linux_amd64.tar.gz \
  --repo NatoNathan/shipyard \
  --signer-workflow NatoNathan/shipyard/.github/workflows/release.yml

gh attestation verify oci://ghcr.io/natonathan/shipyard:${SHIPYARD_VERSION} \
  --repo NatoNathan/shipyard \
  --signer-workflow NatoNathan/shipyard/.github/workflows/release.yml
```

---

### Verify Installation

Check that Shipyard is installed correctly:

```bash
shipyard --version
# Output: shipyard version v0.6.0 (commit: abc1234, built: 2026-02-02T19:14:46Z)

shipyard --help
# Shows available commands
```

**Supported Platforms**:
- macOS: Intel (amd64), Apple Silicon (arm64)
- Linux: x86_64 (amd64), ARM64 (arm64)
- Windows: x86_64 (amd64)

---

### Upgrading Shipyard

Upgrade to the latest version:

```bash
shipyard upgrade
```

The upgrade command automatically detects your installation method (Homebrew, npm, Go install, or script install) and upgrades accordingly.

**Options**:
- `--yes` - Skip confirmation prompt
- `--dry-run` - Show what would happen without upgrading
- `--force` - Force reinstall of current version

**Examples**:
```bash
# Upgrade with confirmation
shipyard upgrade

# Upgrade without confirmation
shipyard upgrade --yes

# See what would change
shipyard upgrade --dry-run
```

**Note**: Docker installations cannot be upgraded with this command. Instead, pull a new image:
```bash
docker pull ghcr.io/natonathan/shipyard:latest
```

### Basic Usage

1. **Set sail** - prepare your repository:
   ```bash
   cd /path/to/your/project
   shipyard init
   ```

2. **Log cargo** when you make changes:
   ```bash
   shipyard add --summary "Fix authentication bug" --type patch
   ```

3. **Check cargo** and chart your course:
   ```bash
   shipyard status
   ```

4. **Sail to the next port** - apply version bumps:
   ```bash
   shipyard version
   ```

5. **Push your voyage** to remote:
   ```bash
   git push --follow-tags
   ```

That's it! Your version files, ship's logs (changelogs), and harbor markers (git tags) are all updated automatically.

## Use Shipyard with AI Coding Agents

This repo ships an [Agent Skill](skills/shipyard-cli/) (`shipyard-cli`) that teaches coding agents
how to write consignments, bump versions, cut pre-releases and configure `shipyard.yaml`. It uses the
open `SKILL.md` format, so the same folder works in every agent below. The agent loads only the
skill's short description up front, and reads the full instructions when a task needs them.

### Claude Code

Install it as a plugin, which also keeps it updated:

```text
/plugin install shipyard --marketplace NatoNathan/shipyard
```

On Claude Code older than 2.1.275, run `/plugin marketplace add NatoNathan/shipyard` and then
`/plugin install shipyard@shipyard`.

### Any agent, with the skills CLI

[`npx skills`](https://github.com/vercel-labs/skills) copies the skill into the folder each agent
reads. Run it in your project, or add `-g` to install it for your user account:

```bash
npx skills add NatoNathan/shipyard --skill shipyard-cli -a <agent>
```

| Agent | `-a` value | Project folder | User folder (`-g`) |
|-------|------------|----------------|--------------------|
| Claude Code | `claude-code` | `.claude/skills/` | `~/.claude/skills/` |
| OpenAI Codex | `codex` | `.agents/skills/` | `~/.agents/skills/` |
| GitHub Copilot (VS Code agent mode, Copilot CLI, cloud agent) | `github-copilot` | `.agents/skills/` | `~/.copilot/skills/` |
| Kiro (IDE and CLI) | `kiro-cli` | `.kiro/skills/` | `~/.kiro/skills/` |
| OpenCode | `opencode` | `.agents/skills/` | `~/.config/opencode/skills/` |
| Cursor | `cursor` | `.agents/skills/` | `~/.cursor/skills/` |
| Gemini CLI | `gemini-cli` | `.agents/skills/` | `~/.gemini/skills/` |

Pass `-a` more than once to install for several agents. Codex, Copilot, OpenCode and Cursor all
document `.agents/skills/` as a project folder, so one project install covers all four.

### Native installers

Some agents can install skills themselves:

- **GitHub Copilot**, with GitHub CLI 2.90 or later (`gh skill` is in public preview):
  `gh skill install NatoNathan/shipyard shipyard-cli`
- **Gemini CLI**: `gemini skills install https://github.com/NatoNathan/shipyard --path skills/shipyard-cli`.
  It installs for your user by default; add `--scope workspace` to install for the current project only.
- **Codex**: ask its built-in `$skill-installer` to install `skills/shipyard-cli` from
  `NatoNathan/shipyard`, then restart Codex.

### By hand

Copy [`skills/shipyard-cli/`](skills/shipyard-cli/) into the agent's skills folder from the table
above, keeping the folder name `shipyard-cli`. For example:

```bash
git clone --depth 1 https://github.com/NatoNathan/shipyard /tmp/shipyard
mkdir -p .agents/skills && cp -r /tmp/shipyard/skills/shipyard-cli .agents/skills/
```

Notes:
- **Kiro**: the default agent loads `.kiro/skills/` automatically. A custom agent only loads skills
  you list in its `resources`, for example `"skill://.kiro/skills/*/SKILL.md"` in `.kiro/agents/<agent>.json`.
- **Agents without skill support**: point them at the skill from their instructions file instead,
  for example a line in `AGENTS.md` or the tool's custom instructions saying "For Shipyard
  (versioning and releases), follow `.agents/skills/shipyard-cli/SKILL.md`".
- Skills are copied, not linked, so re-run the install to pick up updates. The Claude Code plugin
  updates itself.

## Documentation

**Getting Started**:
- [Basic Usage](#basic-usage) - Step-by-step workflow
- [Configuration Examples](examples/) - Real-world configuration examples

**Reference**:
- [Configuration Reference](docs/configuration.md) - Complete config reference
- [CLI Reference](docs/reference/) - All commands and flags

**Advanced**:
- [Contributing Guide](CONTRIBUTING.md) - Development setup and guidelines

## Use Cases

### Single Repository

Perfect for libraries, applications, or services with one package:

```yaml
packages:
  - name: "app"
    path: "./"
    ecosystem: "go"  # or npm, python, helm, cargo, deno
```

**See**: [Single-repo examples](examples/single-repo/)

### Monorepo with Independent Packages

Multiple packages versioned independently:

```yaml
packages:
  - name: "web-app"
    path: "./apps/web"
    ecosystem: "npm"

  - name: "api-server"
    path: "./services/api"
    ecosystem: "go"
```

**See**: [Basic monorepo example](examples/monorepo/basic/)

### Monorepo with Dependencies

Packages with version propagation:

```yaml
packages:
  - name: "core"
    path: "./packages/core"
    ecosystem: "go"

  - name: "api-client"
    path: "./clients/api"
    ecosystem: "npm"
    dependencies:
      - package: "core"
        strategy: "linked"  # Version changes with core
```

**See**: [Monorepo with dependencies](examples/monorepo/with-dependencies/)

### Custom Templates

Use your own changelog and release note formats:

```yaml
templates:
  changelog:
    source: builtin:keepachangelog   # or a path to your own .tmpl file
  tagName:
    inline: "{{ .Package }}/v{{ .Version }}"
```

**See**: [Template examples](examples/templates/)

## Commands

### Core Commands

- **`shipyard init`** - Set sail - prepare your repository
- **`shipyard add`** - Log cargo in the ship's manifest
- **`shipyard status`** - Check cargo and chart your course
- **`shipyard version`** - Sail to the next port
- **`shipyard release-notes`** - Tell the tale of your voyage

### Flags

Global flags:
- `--json` - JSON output for automation
- `--verbose` - Detailed logging
- `--quiet` - Suppress output

See the [CLI reference](docs/reference/) for complete documentation.

### Exit Codes

| Code | Meaning |
|------|---------|
| `0` | Success, including read-only commands with no pending work |
| `1` | Invalid configuration, filesystem failure, git failure, or other command error |
| `2` | A pre-release or snapshot command has no pending consignments, or promotion cannot advance |
| `3` | Promotion was requested without pre-release state |

Read-only commands treat absent optional state (such as an empty consignments directory or missing history file) as no work, while malformed or inaccessible paths remain errors.



## Configuration

Shipyard configuration lives in `.shipyard/shipyard.yaml`:

```yaml
# Define packages
packages:
  - name: "app"
    path: "./"
    ecosystem: "go"
    dependencies: []

# Optional: Custom templates (each is a map with source: or inline:)
templates:
  changelog:
    source: builtin:default
  tagName:
    inline: "v{{ .Version }}"   # monorepos need the package name, e.g. "{{ .Package }}/v{{ .Version }}"

# Optional: GitHub integration (used by `shipyard release`, needs GITHUB_TOKEN)
github:
  owner: "your-org"
  repo: "your-repo"
```

**Supported Ecosystems**:
- **Go**: `version.go` with `const Version = "X.Y.Z"` or `go.mod` with `// version: X.Y.Z`
- **NPM**: `package.json` with `"version": "X.Y.Z"`
- **Python**: `pyproject.toml` (Poetry or PEP 621), `__version__.py`, or `setup.py`
- **Helm**: `Chart.yaml` with `version: X.Y.Z`
- **Cargo (Rust)**: `Cargo.toml` with `version = "X.Y.Z"` in `[package]`
- **Deno**: `deno.json` or `deno.jsonc` with `"version": "X.Y.Z"`

See the [configuration reference](docs/configuration.md) for full details and [examples/](examples/) for real-world configurations.

## Development

Contributions are welcome! See [CONTRIBUTING.md](CONTRIBUTING.md) for:
- Development setup
- Testing guidelines
- Code style conventions
- Pull request process

### Quick Development Setup

```bash
# Clone repository
git clone https://github.com/natonathan/shipyard.git
cd shipyard

# Install dependencies and build
just dev-setup
just build

# Run tests
just test

# Run CLI locally
just run status

# Log cargo for your changes (required for PRs)
shipyard add --summary "Add new feature" --type minor
```

**Important**: All PRs that modify code must include a consignment (cargo manifest). This is enforced by CI and ensures proper version tracking.

## License

MIT License - see [LICENSE](LICENSE) for details

## Credits

Built with:
- [Cobra](https://github.com/spf13/cobra) - CLI framework
- [Bubble Tea](https://github.com/charmbracelet/bubbletea) - Terminal UI
- [Glamour](https://github.com/charmbracelet/glamour) - Markdown rendering
- [Lipgloss](https://github.com/charmbracelet/lipgloss) - Terminal styling

---

**Questions?** Open an issue at https://github.com/natonathan/shipyard/issues
