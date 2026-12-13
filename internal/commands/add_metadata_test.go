package commands

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/NatoNathan/shipyard/internal/config"
	"github.com/NatoNathan/shipyard/internal/consignment"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// setupMetadataProject creates a git repo with a single package and the given metadata fields.
func setupMetadataProject(t *testing.T, fields []config.MetadataField) string {
	t.Helper()
	dir := t.TempDir()
	initGitRepo(t, dir)
	initShipyardConfig(t, dir)

	configPath := filepath.Join(dir, ".shipyard", "shipyard.yaml")
	cfg, err := config.LoadFromDir(dir)
	require.NoError(t, err)
	cfg.Packages = cfg.Packages[:1]
	cfg.Metadata = config.MetadataConfig{Fields: fields}
	require.NoError(t, config.WriteConfig(cfg, configPath))
	return dir
}

// readOnlyConsignment returns the single consignment written to dir.
func readOnlyConsignment(t *testing.T, dir string) *consignment.Consignment {
	t.Helper()
	all, err := consignment.ReadAllConsignments(filepath.Join(dir, ".shipyard", "consignments"))
	require.NoError(t, err)
	require.Len(t, all, 1)
	return all[0]
}

// runAddCLI runs the add command through cobra so flag parsing is exercised.
func runAddCLI(t *testing.T, dir string, args ...string) error {
	t.Helper()
	t.Chdir(dir)
	cmd := NewAddCommand()
	cmd.SetArgs(args)
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetErr(&bytes.Buffer{})
	return cmd.Execute()
}

// Regression: --metadata was a StringSlice flag, so "labels=a,b" was split
// into "labels=a" and "b" and failed with "invalid metadata format: b".
func TestAddCommand_MetadataFlagKeepsCommas(t *testing.T) {
	dir := setupMetadataProject(t, []config.MetadataField{
		{Name: "labels", Type: "list"},
		{Name: "owners", Type: "map"},
		{Name: "note", Type: "string"},
	})

	err := runAddCLI(t, dir,
		"-t", "patch", "-s", "Fix it",
		"-m", "labels=ui,auth",
		"-m", `owners={"web":"ana","api":"bo"}`,
		"--metadata", "note=fast, safe",
	)
	require.NoError(t, err)

	c := readOnlyConsignment(t, dir)
	assert.Equal(t, []interface{}{"ui", "auth"}, c.Metadata["labels"])
	assert.Equal(t, map[string]interface{}{"web": "ana", "api": "bo"}, c.Metadata["owners"])
	assert.Equal(t, "fast, safe", c.Metadata["note"])
}

// Regression: a field's default let validation pass but was never written,
// so templates and release-notes filters couldn't see it.
func TestAddCommand_MetadataDefaultsAreWritten(t *testing.T) {
	minRisk := 1
	dir := setupMetadataProject(t, []config.MetadataField{
		{Name: "team", Required: true, Default: "platform", AllowedValues: []string{"platform", "web"}},
		{Name: "risk", Type: "int", Default: "2", Min: &minRisk},
		{Name: "issue"},
	})

	err := runAdd(dir, AddOptions{
		Packages: []string{"core"},
		Type:     "patch",
		Summary:  "Fix it",
		Metadata: map[string]string{"issue": "WEB-1"},
		Quiet:    true,
	})
	require.NoError(t, err)

	c := readOnlyConsignment(t, dir)
	assert.Equal(t, "platform", c.Metadata["team"])
	assert.Equal(t, 2, c.Metadata["risk"], "default is parsed by the field's type")
	assert.Equal(t, "WEB-1", c.Metadata["issue"])
}

func TestAddCommand_MetadataDefaultDoesNotOverrideValue(t *testing.T) {
	dir := setupMetadataProject(t, []config.MetadataField{
		{Name: "team", Default: "platform"},
	})

	err := runAdd(dir, AddOptions{
		Packages: []string{"core"},
		Type:     "patch",
		Summary:  "Fix it",
		Metadata: map[string]string{"team": "web"},
		Quiet:    true,
	})
	require.NoError(t, err)
	assert.Equal(t, "web", readOnlyConsignment(t, dir).Metadata["team"])
}

func TestAddCommand_MetadataDefaultsWithNoFlags(t *testing.T) {
	dir := setupMetadataProject(t, []config.MetadataField{
		{Name: "team", Default: "platform"},
	})

	require.NoError(t, runAdd(dir, AddOptions{
		Packages: []string{"core"},
		Type:     "patch",
		Summary:  "Fix it",
		Quiet:    true,
	}))
	assert.Equal(t, "platform", readOnlyConsignment(t, dir).Metadata["team"])
}

func TestAddCommand_InvalidMetadataDefaultFails(t *testing.T) {
	dir := setupMetadataProject(t, []config.MetadataField{
		{Name: "team", Default: "ops", AllowedValues: []string{"platform", "web"}},
	})

	err := runAdd(dir, AddOptions{
		Packages: []string{"core"},
		Type:     "patch",
		Summary:  "Fix it",
		Quiet:    true,
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "team")

	entries, readErr := os.ReadDir(filepath.Join(dir, ".shipyard", "consignments"))
	require.NoError(t, readErr)
	assert.Empty(t, entries, "no consignment is written when the default is invalid")
}
