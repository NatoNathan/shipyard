package commands

import (
	"os"
	"path/filepath"
	"testing"

	gogit "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/NatoNathan/shipyard/internal/history"
)

// setupLinkedMonorepo creates a git repo with core and api (api depends on core,
// linked), both at coreVer/apiVer, and one minor consignment for core only.
func setupLinkedMonorepo(t *testing.T, templates, coreVer, apiVer string) string {
	t.Helper()
	dir := t.TempDir()
	write := func(rel, content string) {
		path := filepath.Join(dir, rel)
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0755))
		require.NoError(t, os.WriteFile(path, []byte(content), 0644))
	}
	write(".shipyard/shipyard.yaml", `packages:
  - name: core
    path: ./core
    ecosystem: go
  - name: api
    path: ./api
    ecosystem: go
    dependencies:
      - package: core
        strategy: linked
`+templates)
	write(".shipyard/history.json", "[]")
	write("core/version.go", "package core\n\nconst Version = \""+coreVer+"\"\n")
	write("api/version.go", "package api\n\nconst Version = \""+apiVer+"\"\n")
	write(".shipyard/consignments/20260101-000000-aaaaaa.md", `---
id: 20260101-000000-aaaaaa
timestamp: 2026-01-01T00:00:00Z
packages: [core]
changeType: minor
---

Add core feature
`)

	repo, err := gogit.PlainInit(dir, false)
	require.NoError(t, err)
	wt, err := repo.Worktree()
	require.NoError(t, err)
	_, err = wt.Add(".")
	require.NoError(t, err)
	_, err = wt.Commit("initial commit", &gogit.CommitOptions{
		Author: &object.Signature{Name: "Test", Email: "test@example.com"},
	})
	require.NoError(t, err)
	return dir
}

const perPackageTags = `templates:
  changelog:
    source: builtin:default
  tagName:
    inline: "{{ .Package }}/v{{ .Version }}"
`

// Regression: a package bumped only through a linked dependency got a new
// version file and tag but no history entry or changelog, so `release` would
// publish its previous version.
func TestVersion_PropagatedBumpIsRecordedInHistory(t *testing.T) {
	dir := setupLinkedMonorepo(t, perPackageTags, "1.0.0", "2.0.0")

	require.NoError(t, runVersionWithDir(dir, &VersionCommandOptions{}))

	entries, err := history.ReadHistory(filepath.Join(dir, ".shipyard", "history.json"))
	require.NoError(t, err)
	apiEntries := history.FilterByPackage(entries, "api")
	require.Len(t, apiEntries, 1)
	assert.Equal(t, "2.1.0", apiEntries[0].Version)
	assert.Equal(t, "api/v2.1.0", apiEntries[0].Tag)
	require.Len(t, apiEntries[0].Consignments, 1)
	assert.Equal(t, "Updated dependencies: core 1.1.0", apiEntries[0].Consignments[0].Summary)
	assert.Equal(t, "minor", apiEntries[0].Consignments[0].ChangeType)

	changelog, err := os.ReadFile(filepath.Join(dir, "api", "CHANGELOG.md"))
	require.NoError(t, err)
	assert.Contains(t, string(changelog), "2.1.0")
	assert.Contains(t, string(changelog), "Updated dependencies: core 1.1.0")
}

// Regression: with the single-package "v{{ .Version }}" template, two packages
// reaching the same version collided on the same tag. It now fails with a clear
// message before touching git, and leaves the working tree as it was.
func TestVersion_DuplicateTagNamesFailCleanly(t *testing.T) {
	dir := setupLinkedMonorepo(t, `templates:
  changelog:
    source: builtin:default
  tagName:
    source: builtin:default
`, "1.0.0", "1.0.0")

	err := runVersionWithDir(dir, &VersionCommandOptions{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), `would all be tagged "v1.1.0"`)

	content, readErr := os.ReadFile(filepath.Join(dir, "core", "version.go"))
	require.NoError(t, readErr)
	assert.Contains(t, string(content), `"1.0.0"`, "version file should be rolled back")
}

// Regression: a templates block without changelog dereferenced a nil pointer,
// and the panic skipped rollback, leaving version files modified.
func TestVersion_TemplatesWithoutChangelog(t *testing.T) {
	dir := setupLinkedMonorepo(t, `templates:
  tagName:
    inline: "{{ .Package }}/v{{ .Version }}"
`, "1.0.0", "2.0.0")

	require.NoError(t, runVersionWithDir(dir, &VersionCommandOptions{}))

	content, err := os.ReadFile(filepath.Join(dir, "core", "version.go"))
	require.NoError(t, err)
	assert.Contains(t, string(content), `"1.1.0"`)
}
