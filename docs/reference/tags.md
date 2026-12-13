# tags - Print artifact tags for a package

## Synopsis

```bash
shipyard tags <package> [--format docker] [--image NAME] [--json]
```

## Description

Prints the tags to publish an artifact under, for the package's **current** version
(read the same way as every other command: from its version file, or from git tags
for tag-based packages).

With `--format docker` (the default and only format), tags come from the package's
`docker.imageTags` templates. The default is the full version, `major.minor`,
`major` and `latest`.

- Prereleases (`1.3.0-rc.1`) only get their full version tag, so they never move
  `latest` or a floating `1` / `1.3` tag.
- Semver build metadata uses `+`, which image tags don't allow, so `+` becomes `-`.
- Each tag must be a valid image tag (`[A-Za-z0-9_.-]`, max 128 chars).

Shipyard does not build or push images. Use this in the CI step that does.

## Options

| Option | Description |
|--------|-------------|
| `--format` | Tag format. Only `docker` is supported |
| `--image` | Image name to prefix each tag with, e.g. `ghcr.io/acme/api` |

Global options `--json`, `--quiet` and `--verbose` apply.

## Examples

```bash
shipyard tags api-image
```

```
1.4.0
1.4
1
latest
```

```bash
docker buildx build $(shipyard tags api-image --image ghcr.io/acme/api | sed 's/^/--tag /') .
```

```bash
shipyard tags api-image --json
```

```json
{
  "package": "api-image",
  "version": "1.4.0",
  "tags": ["1.4.0", "1.4", "1", "latest"]
}
```

In CI, fetch tags first (`fetch-depth: 0`) if the package reads its version from git tags.
