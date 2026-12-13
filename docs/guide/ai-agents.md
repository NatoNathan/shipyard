# AI agents

Shipyard ships an [agent skill](https://github.com/NatoNathan/shipyard/tree/main/skills/shipyard-cli) that teaches coding agents how to write consignments, run releases and configure Shipyard. It uses the open `SKILL.md` format, so the same folder works in Claude Code, Codex, GitHub Copilot, Kiro, OpenCode, Cursor, Gemini CLI and other agents that support skills.

## Claude Code plugin

The repository is a Claude Code plugin marketplace. In Claude Code 2.1.275 or later:

```
/plugin install shipyard --marketplace NatoNathan/shipyard
```

On older versions:

```
/plugin marketplace add NatoNathan/shipyard
/plugin install shipyard@shipyard
```

The skill then appears as `shipyard:shipyard-cli`. It adds about 100 tokens to each session, and about 4k when the skill is used.

## Any agent, with the skills CLI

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

## Native installers

Some agents can install skills themselves:

- **GitHub Copilot**, with GitHub CLI 2.90 or later (`gh skill` is in public preview):
  `gh skill install NatoNathan/shipyard shipyard-cli`
- **Gemini CLI**: `gemini skills install https://github.com/NatoNathan/shipyard --path skills/shipyard-cli`.
  It installs for your user by default; add `--scope workspace` to install for the current project only.
- **Codex**: ask its built-in `$skill-installer` to install `skills/shipyard-cli` from
  `NatoNathan/shipyard`, then restart Codex.

## By hand

Copy [`skills/shipyard-cli/`](https://github.com/NatoNathan/shipyard/tree/main/skills/shipyard-cli) into the agent's skills folder from the table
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

## Docs for agents

This site publishes machine-readable copies of the docs:

- [`/llms.txt`](https://shipyard.tamez.dev/llms.txt): an index of every page.
- [`/llms-full.txt`](https://shipyard.tamez.dev/llms-full.txt): the full docs in one file.

Point an agent at either when it needs the reference without browsing.

## Tips

- Ask the agent to run `shipyard status` after adding a consignment; it shows the version impact in one line per package.
- Agents tend to pick `minor` for everything. Tell it your project's rules, or add a `metadata` field the consignment must fill in.
