package installscript

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// runVerifyProvenance sources install.sh (without running main) and calls
// verify_provenance with a controlled PATH, so a fake `gh` can be injected.
func runVerifyProvenance(t *testing.T, version string, env []string, fakeGH string) (exitCode int, output string) {
	t.Helper()
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("sh not available")
	}

	script, err := filepath.Abs("../../install.sh")
	require.NoError(t, err)

	binDir := t.TempDir()
	// Tools install.sh helpers use (printf is a builtin; sort/head/awk are not).
	for _, tool := range []string{"sort", "head"} {
		p, err := exec.LookPath(tool)
		require.NoError(t, err)
		require.NoError(t, os.Symlink(p, filepath.Join(binDir, tool)))
	}
	if fakeGH != "" {
		require.NoError(t, os.WriteFile(filepath.Join(binDir, "gh"), []byte(fakeGH), 0o755))
	}

	archive := filepath.Join(t.TempDir(), "shipyard.tar.gz")
	require.NoError(t, os.WriteFile(archive, []byte("archive"), 0o644))

	cmd := exec.Command(sh, "-c", `. "$1"; verify_provenance "$2" "$3"`, "sh", script, archive, version)
	cmd.Env = append([]string{"PATH=" + binDir, "SHIPYARD_INSTALL_SOURCED=1", "HOME=" + t.TempDir()}, env...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		exitErr, ok := err.(*exec.ExitError)
		require.True(t, ok, "unexpected error: %v", err)
		return exitErr.ExitCode(), string(out)
	}
	return 0, string(out)
}

const (
	ghAllOK       = "#!/bin/sh\nexit 0\n"
	ghVerifyFails = "#!/bin/sh\n[ \"$1\" = auth ] && exit 0\nexit 1\n"
	ghNoAuth      = "#!/bin/sh\n[ \"$1\" = auth ] && exit 1\nexit 0\n"
	// Records its arguments so the test can assert on them.
	ghRecordArgs = "#!/bin/sh\n[ \"$1\" = auth ] && exit 0\necho \"$@\" > \"$GH_ARGS_FILE\"\nexit 0\n"
)

func TestInstallScript_VerifyProvenance(t *testing.T) {
	tests := []struct {
		name         string
		version      string
		gh           string
		env          []string
		wantExit     int
		wantContains string
	}{
		{"gh verifies", "v0.8.0", ghAllOK, nil, 0, "Build provenance verified"},
		{"gh verification fails", "v0.8.0", ghVerifyFails, nil, 1, "verification failed"},
		{"gh missing warns and continues", "v0.8.0", "", nil, 0, "NOT verified"},
		{"gh unauthenticated warns and continues", "v0.8.0", ghNoAuth, nil, 0, "not authenticated"},
		{"pre-attestation release skipped", "v0.7.3", ghVerifyFails, nil, 0, "predates build provenance"},
		{"first attested release verified", "v0.7.4", ghVerifyFails, nil, 1, "verification failed"},
		{"prerelease of newer version verified", "v0.9.0-rc.1", ghVerifyFails, nil, 1, "verification failed"},
		{"explicit skip", "v0.8.0", ghVerifyFails, []string{"SKIP_PROVENANCE=1"}, 0, "SKIP_PROVENANCE"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, out := runVerifyProvenance(t, tt.version, tt.env, tt.gh)
			assert.Equal(t, tt.wantExit, code, out)
			assert.Contains(t, out, tt.wantContains)
		})
	}
}

func TestInstallScript_VerifyProvenance_GHArguments(t *testing.T) {
	argsFile := filepath.Join(t.TempDir(), "args")
	code, out := runVerifyProvenance(t, "v0.8.0", []string{"GH_ARGS_FILE=" + argsFile}, ghRecordArgs)
	require.Equal(t, 0, code, out)

	args, err := os.ReadFile(argsFile)
	require.NoError(t, err)
	got := strings.TrimSpace(string(args))
	assert.True(t, strings.HasPrefix(got, "attestation verify "), got)
	assert.Contains(t, got, "--repo NatoNathan/shipyard")
	assert.Contains(t, got, "--signer-workflow NatoNathan/shipyard/.github/workflows/release.yml")
}
