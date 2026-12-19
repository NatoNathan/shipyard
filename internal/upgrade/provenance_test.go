package upgrade

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/NatoNathan/shipyard/internal/logger"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeVerifier struct {
	err   error
	calls int
	path  string
	data  []byte
}

func (f *fakeVerifier) Verify(_ context.Context, archivePath string) error {
	f.calls++
	f.path = archivePath
	f.data, _ = os.ReadFile(archivePath)
	return f.err
}

func TestRequiresAttestation(t *testing.T) {
	tests := []struct {
		tag  string
		want bool
	}{
		{"v0.7.3", false},
		{"v0.6.0", false},
		{"v0.7.4", true},
		{"v0.7.5", true},
		{"v0.8.0", true},
		{"v1.0.0", true},
		{"v0.7.4-rc.1", false}, // prerelease sorts before v0.7.4
		{"not-a-version", true},
		{"", true},
	}
	for _, tt := range tests {
		t.Run(tt.tag, func(t *testing.T) {
			assert.Equal(t, tt.want, requiresAttestation(tt.tag))
		})
	}
}

func TestGHVerifier(t *testing.T) {
	tests := []struct {
		name         string
		ghMissing    bool
		authErr      error
		verifyErr    error
		wantErr      bool
		wantUnavail  bool
		wantVerified bool
	}{
		{name: "gh missing", ghMissing: true, wantErr: true, wantUnavail: true},
		{name: "gh not authenticated", authErr: errors.New("exit status 1"), wantErr: true, wantUnavail: true},
		{name: "verification fails", verifyErr: errors.New("exit status 1"), wantErr: true},
		{name: "verification passes", wantVerified: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var ran [][]string
			v := &ghVerifier{
				lookPath: func(string) (string, error) {
					if tt.ghMissing {
						return "", errors.New("not found")
					}
					return "/usr/bin/gh", nil
				},
				run: func(_ context.Context, name string, args ...string) ([]byte, error) {
					ran = append(ran, append([]string{name}, args...))
					if args[0] == "auth" {
						return []byte("auth output"), tt.authErr
					}
					return []byte("verify output"), tt.verifyErr
				},
			}

			err := v.Verify(context.Background(), "/tmp/a.tar.gz")

			assert.Equal(t, tt.wantErr, err != nil)
			assert.Equal(t, tt.wantUnavail, errors.Is(err, ErrProvenanceUnavailable))
			if tt.wantVerified {
				require.Len(t, ran, 2)
				assert.Equal(t, []string{"/usr/bin/gh", "attestation", "verify", "/tmp/a.tar.gz",
					"--repo", "NatoNathan/shipyard",
					"--signer-workflow", "NatoNathan/shipyard/.github/workflows/release.yml"}, ran[1])
			}
			if tt.verifyErr != nil {
				assert.Contains(t, err.Error(), "verify output")
			}
			if tt.ghMissing || tt.authErr != nil {
				for _, r := range ran {
					assert.NotContains(t, r, "verify", "must not attempt verification when gh is unusable")
				}
			}
		})
	}
}

func buildTarball(t *testing.T, content string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	require.NoError(t, tw.WriteHeader(&tar.Header{Name: "shipyard", Mode: 0o755, Size: int64(len(content))}))
	_, err := tw.Write([]byte(content))
	require.NoError(t, err)
	require.NoError(t, tw.Close())
	require.NoError(t, gz.Close())
	return buf.Bytes()
}

// Full Upgrade() flow against a mocked release server.
func TestScriptUpgrader_Upgrade_Provenance(t *testing.T) {
	platform := fmt.Sprintf("%s_%s", runtime.GOOS, runtime.GOARCH)

	tests := []struct {
		name          string
		tag           string
		verifyErr     error
		wantErr       string
		wantVerifyRun bool
		wantInstalled bool
		wantLog       string
	}{
		{name: "attested release verifies", tag: "v0.8.0", wantVerifyRun: true, wantInstalled: true, wantLog: "provenance verified"},
		{name: "verification failure aborts upgrade", tag: "v0.8.0", verifyErr: errors.New("no matching attestation"),
			wantErr: "provenance verification failed", wantVerifyRun: true},
		{name: "gh unavailable warns and continues", tag: "v0.8.0",
			verifyErr:     fmt.Errorf("%w: the gh CLI is not installed", ErrProvenanceUnavailable),
			wantVerifyRun: true, wantInstalled: true, wantLog: "NOT verified"},
		{name: "pre-attestation release is skipped with warning", tag: "v0.7.3", wantInstalled: true, wantLog: "predates build provenance"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tarball := buildTarball(t, "new binary")
			sum := sha256.Sum256(tarball)
			archiveName := fmt.Sprintf("shipyard_%s_%s.tar.gz", tt.tag, platform)
			checksums := fmt.Sprintf("%s  %s\n", hex.EncodeToString(sum[:]), archiveName)

			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/archive":
					_, _ = w.Write(tarball)
				case "/checksums":
					_, _ = w.Write([]byte(checksums))
				default:
					http.NotFound(w, r)
				}
			}))
			defer server.Close()

			binaryPath := filepath.Join(t.TempDir(), "shipyard")
			require.NoError(t, os.WriteFile(binaryPath, []byte("old binary"), 0o755))

			var logs bytes.Buffer
			fv := &fakeVerifier{err: tt.verifyErr}
			u := &ScriptUpgrader{
				binaryPath: binaryPath,
				log:        logger.New(&logs, logger.LevelInfo, false),
				verifier:   fv,
			}
			release := &ReleaseInfo{
				TagName: tt.tag,
				Assets: []ReleaseAsset{
					{Name: archiveName, DownloadURL: server.URL + "/archive"},
					{Name: "checksums.txt", DownloadURL: server.URL + "/checksums"},
				},
			}

			err := u.Upgrade(context.Background(), release)

			if tt.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErr)
			} else {
				require.NoError(t, err)
			}
			if tt.wantVerifyRun {
				assert.Equal(t, 1, fv.calls)
				assert.Equal(t, tarball, fv.data, "verifier must see the exact downloaded archive")
				assert.Equal(t, archiveName, filepath.Base(fv.path))
				_, statErr := os.Stat(fv.path)
				assert.True(t, os.IsNotExist(statErr), "temp archive must be cleaned up")
			} else {
				assert.Equal(t, 0, fv.calls)
			}

			installed, readErr := os.ReadFile(binaryPath)
			require.NoError(t, readErr)
			if tt.wantInstalled {
				assert.Equal(t, "new binary", string(installed))
			} else {
				assert.Equal(t, "old binary", string(installed), "binary must be untouched when verification fails")
			}
			if tt.wantLog != "" {
				assert.Contains(t, strings.ToLower(logs.String()), strings.ToLower(tt.wantLog))
			}
		})
	}
}

func TestScriptUpgrader_Upgrade_ChecksumFailureSkipsProvenance(t *testing.T) {
	platform := fmt.Sprintf("%s_%s", runtime.GOOS, runtime.GOARCH)
	archiveName := fmt.Sprintf("shipyard_v0.8.0_%s.tar.gz", platform)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/checksums" {
			_, _ = fmt.Fprintf(w, "%s  %s\n", strings.Repeat("0", 64), archiveName)
			return
		}
		_, _ = w.Write(buildTarball(t, "x"))
	}))
	defer server.Close()

	fv := &fakeVerifier{}
	u := &ScriptUpgrader{
		binaryPath: filepath.Join(t.TempDir(), "shipyard"),
		log:        logger.New(&bytes.Buffer{}, logger.LevelInfo, false),
		verifier:   fv,
	}
	err := u.Upgrade(context.Background(), &ReleaseInfo{TagName: "v0.8.0", Assets: []ReleaseAsset{
		{Name: archiveName, DownloadURL: server.URL + "/a"},
		{Name: "checksums.txt", DownloadURL: server.URL + "/checksums"},
	}})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "checksum")
	assert.Equal(t, 0, fv.calls)
}
