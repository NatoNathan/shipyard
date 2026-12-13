package commands

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/NatoNathan/shipyard/internal/config"
	"github.com/NatoNathan/shipyard/internal/git"
	gogit "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// setupEcosystemProject writes files, commits them and creates the given tags
func setupEcosystemProject(t *testing.T, cfgYAML string, files map[string]string, tags []string) string {
	t.Helper()
	dir := t.TempDir()
	files[".shipyard/shipyard.yaml"] = cfgYAML
	files[".shipyard/history.json"] = "[]"
	files[".shipyard/consignments/.gitkeep"] = ""
	for name, content := range files {
		p := filepath.Join(dir, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o755))
		require.NoError(t, os.WriteFile(p, []byte(content), 0o644))
	}

	repo, err := gogit.PlainInit(dir, false)
	require.NoError(t, err)
	wt, err := repo.Worktree()
	require.NoError(t, err)
	_, err = wt.Add(".")
	require.NoError(t, err)
	_, err = wt.Commit("initial", &gogit.CommitOptions{
		Author: &object.Signature{Name: "Test", Email: "test@example.com"},
	})
	require.NoError(t, err)
	for _, tag := range tags {
		require.NoError(t, git.CreateLightweightTag(dir, tag))
	}
	return dir
}

const monorepoConfig = `packages:
  - name: api
    path: services/api
    ecosystem: npm
    extraFiles:
      - path: openapi.yaml
        pattern: 'version: (?P<version>\S+)'
  - name: api-image
    path: services/api
    ecosystem: docker
    docker:
      versionArg: VERSION
      imageTags: ["{{ .Version }}", "{{ .Major }}.{{ .Minor }}"]
    templates:
      tagName:
        inline: "{{ .Package }}/v{{ .Version }}"
  - name: vpc
    path: modules/vpc
    ecosystem: opentofu
    initialVersion: 0.1.0
    templates:
      tagName:
        inline: "{{ .Package }}-v{{ .Version }}"
  - name: lib
    path: lib
    ecosystem: go
    versionFiles: [tag-only]
    templates:
      tagName:
        source: builtin:go
templates:
  changelog:
    source: builtin:default
  tagName:
    source: builtin:default
`

func monorepoFiles() map[string]string {
	return map[string]string{
		"services/api/package.json": `{"name":"api","version":"1.0.0"}`,
		"services/api/openapi.yaml": "info:\n  version: 1.0.0\n",
		"services/api/Dockerfile":   "ARG VERSION=2.3.0\nFROM alpine\n",
		"modules/vpc/main.tf":       "",
		"lib/go.mod":                "module example.com/lib\n",
	}
}

func TestNewEcosystems_LoadAndReadVersions(t *testing.T) {
	dir := setupEcosystemProject(t, monorepoConfig, monorepoFiles(), []string{"lib/v0.4.0", "lib/v0.5.1", "v9.9.9"})

	cfg, err := config.LoadFromDir(dir)
	require.NoError(t, err)

	// camelCase keys survive Viper's key lowercasing because these are typed fields
	api, _ := cfg.GetPackage("api")
	require.Len(t, api.ExtraFiles, 1)
	img, _ := cfg.GetPackage("api-image")
	require.NotNil(t, img.Docker)
	assert.Equal(t, "VERSION", img.Docker.VersionArg)
	assert.Equal(t, []string{"{{ .Version }}", "{{ .Major }}.{{ .Minor }}"}, img.Docker.ImageTags)

	versions, err := ReadAllCurrentVersions(dir, cfg)
	require.NoError(t, err)
	assert.Equal(t, "1.0.0", versions["api"].String())
	assert.Equal(t, "2.3.0", versions["api-image"].String())
	assert.Equal(t, "0.1.0", versions["vpc"].String(), "no tags yet: initialVersion")
	assert.Equal(t, "0.5.1", versions["lib"].String(), "go tag-only reads tags, not files")
}

func TestNewEcosystems_SharedTagPatternIsRefused(t *testing.T) {
	cfgYAML := `packages:
  - name: api
    path: api
    ecosystem: npm
  - name: vpc
    path: vpc
    ecosystem: terraform
templates:
  tagName:
    source: builtin:default
`
	dir := setupEcosystemProject(t, cfgYAML, map[string]string{
		"api/package.json": `{"name":"api","version":"1.0.0"}`,
		"vpc/main.tf":      "",
	}, []string{"v1.0.0"})

	cfg, err := config.LoadFromDir(dir)
	require.NoError(t, err)
	_, err = ReadAllCurrentVersions(dir, cfg)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "same tag pattern")
}

func TestNewEcosystems_VersionCommandEndToEnd(t *testing.T) {
	files := monorepoFiles()
	files[".shipyard/consignments/20260101-120000-abc123.md"] = `---
id: 20260101-120000-abc123
timestamp: 2026-01-01T12:00:00Z
packages: [api, api-image, vpc]
changeType: minor
---

Add things
`
	dir := setupEcosystemProject(t, monorepoConfig, files, []string{"vpc-v0.2.0", "lib/v0.5.1"})
	require.NoError(t, runVersionWithDir(dir, &VersionCommandOptions{}))

	read := func(p string) string {
		b, err := os.ReadFile(filepath.Join(dir, p))
		require.NoError(t, err)
		return string(b)
	}
	assert.Contains(t, read("services/api/package.json"), `"version":"1.1.0"`)
	assert.Equal(t, "info:\n  version: 1.1.0\n", read("services/api/openapi.yaml"))
	assert.Equal(t, "ARG VERSION=2.4.0\nFROM alpine\n", read("services/api/Dockerfile"))

	for _, tag := range []string{"api-image/v2.4.0", "vpc-v0.3.0"} {
		exists, err := git.VerifyTagExists(dir, tag)
		require.NoError(t, err)
		assert.True(t, exists, "tag %s", tag)
	}

	// The commit must include the extra file
	repo, err := gogit.PlainOpen(dir)
	require.NoError(t, err)
	wt, err := repo.Worktree()
	require.NoError(t, err)
	status, err := wt.Status()
	require.NoError(t, err)
	// Everything is committed, and no lock file is left behind in the repo
	// (this project has no .shipyard/.gitignore, like repos from older inits)
	assert.True(t, status.IsClean(), "uncommitted changes: %v", status)
}

func TestTagsCommand(t *testing.T) {
	dir := setupEcosystemProject(t, monorepoConfig, monorepoFiles(), nil)
	defer changeToDir(t, dir)()

	run := func(args ...string) string {
		cmd := NewTagsCommand()
		var out bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetArgs(args)
		require.NoError(t, cmd.Execute())
		return out.String()
	}

	assert.Equal(t, "2.3.0\n2.3\n", run("api-image"))
	assert.Equal(t, "ghcr.io/acme/api:2.3.0\nghcr.io/acme/api:2.3\n", run("api-image", "--image", "ghcr.io/acme/api"))
	// Non-docker packages get the default tag set
	assert.Equal(t, "1.0.0\n1.0\n1\nlatest\n", run("api"))
}

func TestApplyTagOnlyTagDefaults(t *testing.T) {
	cfg := &config.Config{Packages: []config.Package{
		{Name: "api", Ecosystem: config.EcosystemNPM},
		{Name: "img", Ecosystem: config.EcosystemDocker},
		{Name: "vpc", Ecosystem: config.EcosystemOpenTofu},
	}}
	applyTagOnlyTagDefaults(cfg)
	assert.Nil(t, cfg.Packages[0].Templates)
	assert.Nil(t, cfg.Packages[1].Templates, "docker uses the monorepo default")
	assert.Equal(t, "{{ .Package }}-v{{ .Version }}", cfg.Packages[2].Templates.TagName.Inline)

	single := &config.Config{Packages: []config.Package{{Name: "vpc", Ecosystem: config.EcosystemTerraform}}}
	applyTagOnlyTagDefaults(single)
	assert.Nil(t, single.Packages[0].Templates, "single package keeps the global default")
}

func TestNewEcosystems_TagBasedPrereleaseReleasesItsTarget(t *testing.T) {
	cfgYAML := `packages:
  - name: vpc
    path: modules/vpc
    ecosystem: terraform
`
	dir := setupEcosystemProject(t, cfgYAML, map[string]string{
		"modules/vpc/main.tf": "",
		".shipyard/consignments/20260101-120000-abc123.md": `---
id: 20260101-120000-abc123
timestamp: 2026-01-01T12:00:00Z
packages: [vpc]
changeType: minor
---

Add subnets
`,
	}, []string{"v1.1.0", "v1.2.0-rc.1"})

	require.NoError(t, runVersionWithDir(dir, &VersionCommandOptions{}))

	exists, err := git.VerifyTagExists(dir, "v1.2.0")
	require.NoError(t, err)
	assert.True(t, exists, "a minor change after 1.2.0-rc.1 releases 1.2.0, not 1.3.0")
	exists, err = git.VerifyTagExists(dir, "v1.3.0")
	require.NoError(t, err)
	assert.False(t, exists)
}
