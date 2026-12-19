# Installation

Shipyard is a single static binary. Pick whichever channel fits your machine or CI.

::: code-group

```sh [Homebrew]
brew install natonathan/tap/shipyard
```

```sh [npm]
# global install
npm install -g shipyard-cli

# or run without installing
npx shipyard-cli status
```

```sh [Go]
go install github.com/natonathan/shipyard/cmd/shipyard@latest
```

```sh [Script]
# macOS and Linux; installs to /usr/local/bin and verifies checksums
curl -sSL https://raw.githubusercontent.com/natonathan/shipyard/main/install.sh | sh

# choose another directory
curl -sSL https://raw.githubusercontent.com/natonathan/shipyard/main/install.sh | INSTALL_DIR=~/.local/bin sh
```

:::

The npm package downloads the binary for your platform when it is installed.

## GitHub Actions

```yaml
- uses: NatoNathan/shipyard@v0.10.0
```

This installs the latest release on a Linux or macOS runner and verifies it. See [Continuous integration](./ci.md#install-shipyard) for the inputs.

## Docker

Images are published to GHCR for `linux/amd64` and `linux/arm64`, tagged `latest`, `vX.Y.Z` and `X.Y.Z`.

```sh
docker pull ghcr.io/natonathan/shipyard:latest
docker run --rm -v "$PWD":/workspace -w /workspace ghcr.io/natonathan/shipyard:latest status
```

## Direct download

Archives for every platform are attached to each [GitHub release](https://github.com/natonathan/shipyard/releases/latest).

::: code-group

```sh [macOS / Linux]
SHIPYARD_VERSION=v0.7.6   # the release you want
OS=darwin                 # or linux
ARCH=arm64                # or amd64

curl -LO "https://github.com/natonathan/shipyard/releases/download/${SHIPYARD_VERSION}/shipyard_${SHIPYARD_VERSION}_${OS}_${ARCH}.tar.gz"
tar -xzf "shipyard_${SHIPYARD_VERSION}_${OS}_${ARCH}.tar.gz"
sudo mv shipyard /usr/local/bin/shipyard
```

```powershell [Windows]
$v = "v0.7.6"  # the release you want
Invoke-WebRequest -Uri "https://github.com/natonathan/shipyard/releases/download/$v/shipyard_${v}_windows_amd64.zip" -OutFile shipyard.zip
Expand-Archive shipyard.zip -DestinationPath .
```

:::

Supported platforms: macOS (amd64, arm64), Linux (amd64, arm64) and Windows (amd64).

## Verify a release

Release archives and container images carry [GitHub build provenance attestations](https://docs.github.com/en/actions/security-guides/using-artifact-attestations-to-establish-provenance-for-builds). They prove the file was built by this repository's release workflow from the tagged commit. Releases before `v0.7.4` have none.

`install.sh` runs this check for you when the `gh` CLI is installed and authenticated: it aborts if verification fails, and prints a warning (installing on the checksum alone) when `gh` is missing or the release predates attestations. Set `SKIP_PROVENANCE=1` to skip the check explicitly. `shipyard upgrade` does the same for script installs.

```sh
gh attestation verify "shipyard_${SHIPYARD_VERSION}_linux_amd64.tar.gz" \
  --repo NatoNathan/shipyard \
  --signer-workflow NatoNathan/shipyard/.github/workflows/release.yml

gh attestation verify "oci://ghcr.io/natonathan/shipyard:${SHIPYARD_VERSION}" \
  --repo NatoNathan/shipyard \
  --signer-workflow NatoNathan/shipyard/.github/workflows/release.yml
```

## Check it works

```sh
shipyard --version
shipyard --help
```

To update later, see [Upgrading Shipyard](./upgrading.md).
