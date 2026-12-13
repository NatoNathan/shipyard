# Upgrading Shipyard

```sh
shipyard upgrade
```

`upgrade` detects how Shipyard was installed (Homebrew, npm, `go install` or the install script) and upgrades the same way.

| Flag | Effect |
| --- | --- |
| `--yes` | Skip the confirmation prompt |
| `--dry-run` | Show what would happen without upgrading |
| `--force` | Reinstall even if you are on the latest version |

Docker installs can't upgrade themselves. Pull a newer image instead:

```sh
docker pull ghcr.io/natonathan/shipyard:latest
```

Full details: [`shipyard upgrade`](../reference/upgrade.md).
