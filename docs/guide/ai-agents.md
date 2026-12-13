# AI agents

Shipyard ships an [agent skill](https://github.com/NatoNathan/shipyard/tree/main/skills/shipyard-cli) that teaches coding agents such as Claude Code and Cursor how to write consignments, run releases and configure Shipyard.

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

## Other agents

```sh
# Cursor, Claude Code and other agents that support skills
npx skills add NatoNathan/shipyard --agent cursor

# several agents at once
npx skills add NatoNathan/shipyard --agent claude-code --agent cursor

# for every project on this machine
npx skills add NatoNathan/shipyard --global
```

Once installed, the agent picks the skill up when you ask it to "add a consignment", "bump the version", "write the changelog" and similar.

## Docs for agents

This site publishes machine-readable copies of the docs:

- [`/llms.txt`](https://shipyard.tamez.dev/llms.txt): an index of every page.
- [`/llms-full.txt`](https://shipyard.tamez.dev/llms-full.txt): the full docs in one file.

Point an agent at either when it needs the reference without browsing.

## Tips

- Ask the agent to run `shipyard status` after adding a consignment; it shows the version impact in one line per package.
- Agents tend to pick `minor` for everything. Tell it your project's rules, or add a `metadata` field the consignment must fill in.
