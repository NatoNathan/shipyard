package upgrade

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/NatoNathan/shipyard/internal/logger"
)

// Upgrader defines the interface for upgrade strategies
type Upgrader interface {
	Upgrade(ctx context.Context, release *ReleaseInfo) error
	GetUpgradeCommand() string
}

// NewUpgrader creates an appropriate upgrader based on installation method
func NewUpgrader(info *InstallInfo, log *logger.Logger) (Upgrader, error) {
	switch info.Method {
	case InstallMethodHomebrew:
		return &HomebrewUpgrader{log: log}, nil
	case InstallMethodNPM:
		return &NPMUpgrader{log: log}, nil
	case InstallMethodGo:
		return &GoUpgrader{log: log}, nil
	case InstallMethodScript:
		return &ScriptUpgrader{
			binaryPath: info.BinaryPath,
			log:        log,
		}, nil
	default:
		return nil, fmt.Errorf("unsupported installation method: %s", info.Method)
	}
}

// HomebrewUpgrader handles upgrades via Homebrew
type HomebrewUpgrader struct {
	log *logger.Logger
}

func (u *HomebrewUpgrader) Upgrade(ctx context.Context, release *ReleaseInfo) error {
	cmd := exec.CommandContext(ctx, "brew", "upgrade", "natonathan/tap/shipyard")
	cmd.Stdout = u.log.Writer()
	cmd.Stderr = u.log.Writer()
	return cmd.Run()
}

func (u *HomebrewUpgrader) GetUpgradeCommand() string {
	return "brew upgrade natonathan/tap/shipyard"
}

// NPMUpgrader handles upgrades via npm
type NPMUpgrader struct {
	log *logger.Logger
}

func (u *NPMUpgrader) Upgrade(ctx context.Context, release *ReleaseInfo) error {
	cmd := exec.CommandContext(ctx, "npm", "update", "-g", "shipyard-cli")
	cmd.Stdout = u.log.Writer()
	cmd.Stderr = u.log.Writer()
	return cmd.Run()
}

func (u *NPMUpgrader) GetUpgradeCommand() string {
	return "npm update -g shipyard-cli"
}

// GoUpgrader handles upgrades via go install
type GoUpgrader struct {
	log *logger.Logger
}

func (u *GoUpgrader) Upgrade(ctx context.Context, release *ReleaseInfo) error {
	version := release.TagName
	if !isSafeReleaseTag(version) {
		return fmt.Errorf("invalid release tag: %s", version)
	}
	installPath := fmt.Sprintf("github.com/NatoNathan/shipyard/cmd/shipyard@%s", version)

	// #nosec G204 -- command is fixed to `go install`; installPath is constructed
	// from a validated release tag and a constant module path.
	cmd := exec.CommandContext(ctx, "go", "install", installPath)
	cmd.Stdout = u.log.Writer()
	cmd.Stderr = u.log.Writer()
	return cmd.Run()
}

func (u *GoUpgrader) GetUpgradeCommand() string {
	return "go install github.com/NatoNathan/shipyard/cmd/shipyard@latest"
}

func isSafeReleaseTag(tag string) bool {
	if !strings.HasPrefix(tag, "v") || len(tag) < 2 {
		return false
	}
	for _, r := range tag[1:] {
		if (r >= '0' && r <= '9') || r == '.' || r == '-' || r == '+' {
			continue
		}
		return false
	}
	return true
}

// ScriptUpgrader handles upgrades for script/manual installations
type ScriptUpgrader struct {
	binaryPath       string
	log              *logger.Logger
	maxDownloadBytes int64
	verifier         ProvenanceVerifier // nil uses `gh attestation verify`; overridden in tests
}

const (
	defaultUpgradeDownloadTimeout  = 5 * time.Minute
	defaultUpgradeMaxDownloadBytes = int64(200 << 20)
	maxUpgradeRedirects            = 3
)

func (u *ScriptUpgrader) Upgrade(ctx context.Context, release *ReleaseInfo) error {
	// Determine platform string
	platform := fmt.Sprintf("%s_%s", runtime.GOOS, runtime.GOARCH)

	// Find the appropriate asset
	var tarballAsset *ReleaseAsset
	var checksumAsset *ReleaseAsset

	for i := range release.Assets {
		asset := &release.Assets[i]
		if strings.Contains(asset.Name, platform) && strings.HasSuffix(asset.Name, ".tar.gz") {
			tarballAsset = asset
		}
		if asset.Name == "checksums.txt" {
			checksumAsset = asset
		}
	}

	if tarballAsset == nil {
		return fmt.Errorf("no release asset found for platform %s", platform)
	}

	if checksumAsset == nil {
		return fmt.Errorf("no checksums.txt found in release")
	}

	// Download checksum file
	checksums, err := u.downloadFile(ctx, checksumAsset.DownloadURL)
	if err != nil {
		return fmt.Errorf("failed to download checksums: %w", err)
	}

	// Download tarball
	u.log.Info("Downloading %s...", tarballAsset.Name)
	tarballData, err := u.downloadFile(ctx, tarballAsset.DownloadURL)
	if err != nil {
		return fmt.Errorf("failed to download release: %w", err)
	}

	// Verify checksum
	if err := u.verifyChecksum(tarballData, tarballAsset.Name, checksums); err != nil {
		return fmt.Errorf("checksum verification failed: %w", err)
	}

	// Verify build provenance (the checksum comes from the same release, so
	// it alone does not protect against a compromised release)
	if err := u.verifyProvenance(ctx, release.TagName, tarballAsset.Name, tarballData); err != nil {
		return fmt.Errorf("provenance verification failed: %w", err)
	}

	// Extract binary
	u.log.Info("Extracting binary...")
	binaryData, err := u.extractBinary(tarballData)
	if err != nil {
		return fmt.Errorf("failed to extract binary: %w", err)
	}

	// Atomic replacement
	u.log.Info("Installing binary...")
	if err := u.atomicReplace(binaryData); err != nil {
		return fmt.Errorf("failed to replace binary: %w", err)
	}

	return nil
}

func (u *ScriptUpgrader) GetUpgradeCommand() string {
	return "shipyard upgrade"
}

// downloadFile downloads a file from a URL
func (u *ScriptUpgrader) downloadFile(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}

	client := &http.Client{
		Timeout: defaultUpgradeDownloadTimeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= maxUpgradeRedirects {
				return fmt.Errorf("stopped after %d redirects", maxUpgradeRedirects)
			}
			return nil
		},
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download failed with status %d", resp.StatusCode)
	}

	maxBytes := u.maxDownloadBytes
	if maxBytes <= 0 {
		maxBytes = defaultUpgradeMaxDownloadBytes
	}
	if resp.ContentLength > maxBytes {
		return nil, fmt.Errorf("download exceeds maximum size of %d bytes", maxBytes)
	}

	return readLimited(resp.Body, maxBytes)
}

func readLimited(reader io.Reader, maxBytes int64) ([]byte, error) {
	limited := io.LimitReader(reader, maxBytes+1)
	content, err := io.ReadAll(limited)
	if err != nil {
		return nil, err
	}
	if int64(len(content)) > maxBytes {
		return nil, fmt.Errorf("download exceeds maximum size of %d bytes", maxBytes)
	}
	return content, nil
}

// verifyChecksum verifies the SHA256 checksum of the downloaded file
func (u *ScriptUpgrader) verifyChecksum(data []byte, filename string, checksums []byte) error {
	// Calculate actual checksum
	hash := sha256.Sum256(data)
	actualChecksum := hex.EncodeToString(hash[:])

	// Parse checksums file
	lines := strings.Split(string(checksums), "\n")
	for _, line := range lines {
		parts := strings.Fields(line)
		if len(parts) != 2 {
			continue
		}
		if parts[1] == filename {
			expectedChecksum := parts[0]
			if actualChecksum != expectedChecksum {
				return fmt.Errorf("checksum mismatch: expected %s, got %s", expectedChecksum, actualChecksum)
			}
			return nil
		}
	}

	return fmt.Errorf("checksum not found for %s", filename)
}

// extractBinary extracts the binary from a tar.gz archive.
func (u *ScriptUpgrader) extractBinary(tarballData []byte) ([]byte, error) {
	gzipReader, err := gzip.NewReader(bytes.NewReader(tarballData))
	if err != nil {
		return nil, fmt.Errorf("failed to read gzip archive: %w", err)
	}
	defer func() { _ = gzipReader.Close() }()

	tarReader := tar.NewReader(gzipReader)
	for {
		header, err := tarReader.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("failed to read tar archive: %w", err)
		}
		if header.FileInfo().IsDir() {
			continue
		}
		if filepath.Base(header.Name) != "shipyard" {
			continue
		}
		cleanName := filepath.Clean(header.Name)
		if filepath.IsAbs(cleanName) || strings.HasPrefix(cleanName, ".."+string(filepath.Separator)) || cleanName == ".." {
			return nil, fmt.Errorf("unsafe archive path: %s", header.Name)
		}
		maxBytes := u.maxDownloadBytes
		if maxBytes <= 0 {
			maxBytes = defaultUpgradeMaxDownloadBytes
		}
		return readLimited(tarReader, maxBytes)
	}

	return nil, fmt.Errorf("shipyard binary not found in archive")
}

// atomicReplace replaces the current binary with the new one atomically
func (u *ScriptUpgrader) atomicReplace(newBinary []byte) error {
	dir := filepath.Dir(u.binaryPath)
	name := filepath.Base(u.binaryPath)

	// Create temp file in same directory
	tmpFile, err := os.CreateTemp(dir, "."+name+"-new-*")
	if err != nil {
		return fmt.Errorf("failed to create temp file: %w", err)
	}
	tmpPath := tmpFile.Name()
	defer func() { _ = os.Remove(tmpPath) }() // Clean up if something fails

	// Write new binary
	if _, err := tmpFile.Write(newBinary); err != nil {
		_ = tmpFile.Close()
		return fmt.Errorf("failed to write new binary: %w", err)
	}
	_ = tmpFile.Close()

	// Make executable
	// #nosec G302 -- installed CLI binaries must be executable by the user.
	if err := os.Chmod(tmpPath, 0755); err != nil {
		return fmt.Errorf("failed to chmod new binary: %w", err)
	}

	// Backup old binary
	backupPath := u.binaryPath + ".old"
	if err := os.Rename(u.binaryPath, backupPath); err != nil {
		return fmt.Errorf("failed to backup old binary: %w", err)
	}

	// Move new binary into place
	if err := os.Rename(tmpPath, u.binaryPath); err != nil {
		// Try to restore backup
		_ = os.Rename(backupPath, u.binaryPath)
		return fmt.Errorf("failed to install new binary: %w", err)
	}

	// Remove backup on success
	_ = os.Remove(backupPath)

	return nil
}
