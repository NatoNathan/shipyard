package commands

import (
	"os"
	"path/filepath"
	"testing"

	gogit "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/NatoNathan/shipyard/internal/prerelease"
)

// newRepo writes files into a temp dir, commits them, and returns the dir.
func newRepo(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for rel, content := range files {
		path := filepath.Join(dir, rel)
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0755))
		require.NoError(t, os.WriteFile(path, []byte(content), 0644))
	}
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

func consignmentFile(id, pkg, changeType string) string {
	return "---\nid: " + id + "\ntimestamp: 2026-01-01T00:00:00Z\npackages: [" + pkg + "]\nchangeType: " + changeType + "\n---\n\nA change to " + pkg + "\n"
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	require.NoError(t, err)
	return string(b)
}

const twoGoPackages = `packages:
  - name: core
    path: ./core
    ecosystem: go
  - name: api
    path: ./api
    ecosystem: go
templates:
  changelog:
    source: builtin:default
  tagName:
    inline: "{{ .Package }}/v{{ .Version }}"
prerelease:
  stages:
    - name: rc
      order: 1
`

// Regression: Helm appVersion fell back to the chart's own version whenever
// the appDependency package wasn't bumped in the same run.
func TestVersion_HelmAppVersionUsesUnbumpedDependency(t *testing.T) {
	dir := newRepo(t, map[string]string{
		".shipyard/shipyard.yaml": `packages:
  - name: chart
    path: ./chart
    ecosystem: helm
    options:
      appDependency: api
  - name: api
    path: ./api
    ecosystem: go
templates:
  changelog:
    source: builtin:default
  tagName:
    inline: "{{ .Package }}/v{{ .Version }}"
`,
		".shipyard/history.json": "[]",
		"chart/Chart.yaml":       "apiVersion: v2\nname: chart\nversion: 0.1.0\nappVersion: \"3.4.5\"\n",
		"api/version.go":         "package api\n\nconst Version = \"3.4.5\"\n",
		".shipyard/consignments/20260101-000000-aaaaaa.md": consignmentFile("20260101-000000-aaaaaa", "chart", "patch"),
	})

	require.NoError(t, runVersionWithDir(dir, &VersionCommandOptions{}))

	chart := readFile(t, filepath.Join(dir, "chart", "Chart.yaml"))
	assert.Contains(t, chart, "version: 0.1.1")
	assert.Contains(t, chart, `appVersion: "3.4.5"`)
}

// Regression: anything already staged was swept into the release commit.
func TestVersion_RefusesWhenUnrelatedChangesAreStaged(t *testing.T) {
	dir := newRepo(t, map[string]string{
		".shipyard/shipyard.yaml": twoGoPackages,
		".shipyard/history.json":  "[]",
		"core/version.go":         "package core\n\nconst Version = \"1.0.0\"\n",
		"api/version.go":          "package api\n\nconst Version = \"2.0.0\"\n",
		"notes.txt":               "original\n",
		".shipyard/consignments/20260101-000000-aaaaaa.md": consignmentFile("20260101-000000-aaaaaa", "core", "patch"),
	})
	require.NoError(t, os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("work in progress\n"), 0644))
	repo, err := gogit.PlainOpen(dir)
	require.NoError(t, err)
	wt, err := repo.Worktree()
	require.NoError(t, err)
	_, err = wt.Add("notes.txt")
	require.NoError(t, err)

	err = runVersionWithDir(dir, &VersionCommandOptions{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "notes.txt")
	assert.Contains(t, readFile(t, filepath.Join(dir, "core", "version.go")), `"1.0.0"`, "nothing should change")

	// --no-commit doesn't commit, so staged work is no risk
	require.NoError(t, runVersionWithDir(dir, &VersionCommandOptions{NoCommit: true}))
	assert.Contains(t, readFile(t, filepath.Join(dir, "core", "version.go")), `"1.0.1"`)
}

// Regression: `version -p core` deleted the whole prerelease state, losing
// api's pre-release stage and counter.
func TestVersion_PackageFilterKeepsOtherPrereleaseState(t *testing.T) {
	dir := newRepo(t, map[string]string{
		".shipyard/shipyard.yaml":                          twoGoPackages,
		".shipyard/history.json":                           "[]",
		"core/version.go":                                  "package core\n\nconst Version = \"1.0.0\"\n",
		"api/version.go":                                   "package api\n\nconst Version = \"2.0.0\"\n",
		".shipyard/consignments/20260101-000000-aaaaaa.md": consignmentFile("20260101-000000-aaaaaa", "core", "patch"),
		".shipyard/consignments/20260101-000000-bbbbbb.md": consignmentFile("20260101-000000-bbbbbb", "api", "minor"),
		".shipyard/prerelease.yml": `packages:
  core:
    stage: rc
    counter: 1
    targetVersion: 1.0.1
  api:
    stage: rc
    counter: 2
    targetVersion: 2.1.0
`,
	})

	require.NoError(t, runVersionWithDir(dir, &VersionCommandOptions{Packages: []string{"core"}}))

	state, err := prerelease.ReadState(filepath.Join(dir, ".shipyard", "prerelease.yml"))
	require.NoError(t, err)
	assert.NotContains(t, state.Packages, "core")
	require.Contains(t, state.Packages, "api")
	assert.Equal(t, 2, state.Packages["api"].Counter)
}

// Regression: an invalid consignment was skipped with a warning, so its change
// silently missed the release.
func TestVersion_FailsOnInvalidConsignment(t *testing.T) {
	dir := newRepo(t, map[string]string{
		".shipyard/shipyard.yaml":                          twoGoPackages,
		".shipyard/history.json":                           "[]",
		"core/version.go":                                  "package core\n\nconst Version = \"1.0.0\"\n",
		"api/version.go":                                   "package api\n\nconst Version = \"2.0.0\"\n",
		".shipyard/consignments/20260101-000000-aaaaaa.md": consignmentFile("20260101-000000-aaaaaa", "core", "patch"),
		".shipyard/consignments/20260101-000000-bbbbbb.md": consignmentFile("20260101-000000-bbbbbb", "api", "Minor"),
	})

	err := runVersionWithDir(dir, &VersionCommandOptions{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "20260101-000000-bbbbbb.md")
	assert.Contains(t, readFile(t, filepath.Join(dir, "core", "version.go")), `"1.0.0"`)
}

// Regression: the default pre-release tag template has no package name, so two
// packages with the same target collided on one tag after the commit was made.
func TestPrerelease_DuplicateTagsFailBeforeChanges(t *testing.T) {
	dir := newRepo(t, map[string]string{
		".shipyard/shipyard.yaml": `packages:
  - name: core
    path: ./core
    ecosystem: go
  - name: api
    path: ./api
    ecosystem: go
prerelease:
  stages:
    - name: rc
      order: 1
`,
		"core/version.go": "package core\n\nconst Version = \"1.0.0\"\n",
		"api/version.go":  "package api\n\nconst Version = \"1.0.0\"\n",
		".shipyard/consignments/20260101-000000-aaaaaa.md": consignmentFile("20260101-000000-aaaaaa", "core", "minor"),
		".shipyard/consignments/20260101-000000-bbbbbb.md": consignmentFile("20260101-000000-bbbbbb", "api", "minor"),
	})

	err := runPrereleaseWithDir(dir, &PrereleaseCommandOptions{Quiet: true})
	require.Error(t, err)
	assert.Contains(t, err.Error(), `would all be tagged "v1.1.0-rc.1"`)
	assert.Contains(t, readFile(t, filepath.Join(dir, "core", "version.go")), `"1.0.0"`)
}

// init now ignores the lock files that guard history.json and prerelease.yml.
func TestInit_IgnoresLockFiles(t *testing.T) {
	dir := t.TempDir()
	initGitRepo(t, dir)
	require.NoError(t, runInit(dir, InitOptions{Yes: true}))
	assert.Equal(t, "*.lock\n", readFile(t, filepath.Join(dir, ".shipyard", ".gitignore")))
}
