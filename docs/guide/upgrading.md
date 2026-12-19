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

For script installs, `upgrade` verifies the archive's build provenance with the GitHub CLI (`gh attestation verify`) when `gh` is installed and authenticated, and aborts if verification fails. Without `gh` it prints a warning and relies on the checksum only. Releases before `v0.7.4` have no attestations. See [`shipyard upgrade`](../reference/upgrade.md#build-provenance-verification-script-installs).

Docker installs can't upgrade themselves. Pull a newer image instead:

```sh
docker pull ghcr.io/natonathan/shipyard:latest
```

Full details: [`shipyard upgrade`](../reference/upgrade.md).
