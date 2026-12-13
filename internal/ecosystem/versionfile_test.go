package ecosystem

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/NatoNathan/shipyard/internal/config"
	"github.com/NatoNathan/shipyard/pkg/semver"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func writeFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o755))
	require.NoError(t, os.WriteFile(p, []byte(content), 0o644))
	return p
}

func readFile(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	require.NoError(t, err)
	return string(b)
}

func TestVersionFileWholeFile(t *testing.T) {
	dir := t.TempDir()
	p := writeFile(t, dir, "VERSION", "1.2.3\n")
	vf := config.VersionFile{Path: "VERSION"}

	v, err := ReadVersionFile(dir, vf)
	require.NoError(t, err)
	assert.Equal(t, "1.2.3", v.String())

	require.NoError(t, WriteVersionFile(dir, vf, semver.MustParse("1.3.0")))
	assert.Equal(t, "1.3.0\n", readFile(t, p))
}

func TestVersionFilePattern(t *testing.T) {
	gradle := "android {\n  versionName = \"1.2.3\"\n  versionCode = 10203\n}\n"
	tests := []struct {
		name    string
		content string
		vf      config.VersionFile
		want    string
		wantErr string
	}{
		{
			name:    "single match",
			content: gradle,
			vf:      config.VersionFile{Path: "f", Pattern: `versionName = "(?P<version>[^"]+)"`},
			want:    "android {\n  versionName = \"2.0.0\"\n  versionCode = 10203\n}\n",
		},
		{
			name:    "format writes derived value",
			content: gradle,
			vf:      config.VersionFile{Path: "f", Pattern: `versionCode = (?P<version>\d+)`, Format: `{{ .Major }}{{ printf "%02d%02d" .Minor .Patch }}`},
			want:    "android {\n  versionName = \"1.2.3\"\n  versionCode = 20000\n}\n",
		},
		{
			name:    "multiple matches need replace all",
			content: "a=1.0.0\na=1.0.0\n",
			vf:      config.VersionFile{Path: "f", Pattern: `a=(?P<version>\S+)`},
			wantErr: "matched 2 times",
		},
		{
			name:    "replace all",
			content: "a=1.0.0\na=1.0.0\n",
			vf:      config.VersionFile{Path: "f", Pattern: `a=(?P<version>\S+)`, Replace: config.ReplaceAll},
			want:    "a=2.0.0\na=2.0.0\n",
		},
		{
			name:    "no match is an error",
			content: "nothing here\n",
			vf:      config.VersionFile{Path: "f", Pattern: `a=(?P<version>\S+)`},
			wantErr: "no version found",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			p := writeFile(t, dir, "f", tt.content)
			err := WriteVersionFile(dir, tt.vf, semver.MustParse("2.0.0"))
			if tt.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErr)
				assert.Equal(t, tt.content, readFile(t, p), "file must be untouched on error")
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, readFile(t, p))
		})
	}
}

func TestReadVersionFileRejectsDisagreementAndFormat(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "f", "a=1.0.0\na=1.1.0\n")
	_, err := ReadVersionFile(dir, config.VersionFile{Path: "f", Pattern: `a=(?P<version>\S+)`, Replace: config.ReplaceAll})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "different versions")

	_, err = ReadVersionFile(dir, config.VersionFile{Path: "f", Pattern: `a=(?P<version>\S+)`, Format: "x"})
	assert.ErrorContains(t, err, "write-only")
}

func TestVersionFileRejectsSymlink(t *testing.T) {
	dir := t.TempDir()
	outside := writeFile(t, t.TempDir(), "secret", "1.0.0")
	require.NoError(t, os.Symlink(outside, filepath.Join(dir, "VERSION")))

	err := WriteVersionFile(dir, config.VersionFile{Path: "VERSION"}, semver.MustParse("2.0.0"))
	assert.ErrorContains(t, err, "symlink")
	assert.Equal(t, "1.0.0", readFile(t, outside))
}

func TestCustomEcosystem(t *testing.T) {
	t.Run("files must agree", func(t *testing.T) {
		dir := t.TempDir()
		writeFile(t, dir, "VERSION", "1.0.0\n")
		writeFile(t, dir, "openapi.yaml", "info:\n  version: 1.1.0\n")
		c := NewCustomEcosystem(dir, &config.CustomOptions{Files: []config.VersionFile{
			{Path: "VERSION"},
			{Path: "openapi.yaml", Pattern: `version: (?P<version>\S+)`},
		}})
		_, err := c.ReadVersion()
		assert.ErrorContains(t, err, "disagree")
	})

	t.Run("read update and files", func(t *testing.T) {
		dir := t.TempDir()
		writeFile(t, dir, "VERSION", "1.0.0\n")
		p := writeFile(t, dir, "openapi.yaml", "info:\n  version: 1.0.0\n")
		c := NewCustomEcosystem(dir, &config.CustomOptions{Files: []config.VersionFile{
			{Path: "VERSION"},
			{Path: "openapi.yaml", Pattern: `version: (?P<version>\S+)`},
		}})
		v, err := c.ReadVersion()
		require.NoError(t, err)
		assert.Equal(t, "1.0.0", v.String())

		require.NoError(t, c.UpdateVersion(semver.MustParse("1.1.0")))
		assert.Equal(t, "info:\n  version: 1.1.0\n", readFile(t, p))
		assert.Equal(t, []string{"VERSION", "openapi.yaml"}, c.GetVersionFiles())
	})

	t.Run("no files reads tags", func(t *testing.T) {
		c := NewCustomEcosystem(t.TempDir(), nil)
		c.SetContext(&HandlerContext{TagVersion: func() (semver.Version, bool, error) {
			return semver.MustParse("3.1.0"), true, nil
		}})
		v, err := c.ReadVersion()
		require.NoError(t, err)
		assert.Equal(t, "3.1.0", v.String())
		require.NoError(t, c.UpdateVersion(semver.MustParse("3.2.0")))
		assert.Empty(t, c.GetVersionFiles())
	})
}

func TestWithExtraFiles(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "Cargo.toml", "[package]\nname = \"x\"\nversion = \"1.0.0\"\n")
	extra := writeFile(t, dir, "README.md", "Install x@1.0.0\n")

	h := WithExtraFiles(NewCargoEcosystem(dir), dir, []config.VersionFile{
		{Path: "README.md", Pattern: `x@(?P<version>\S+)`},
	})
	require.NoError(t, h.UpdateVersion(semver.MustParse("1.1.0")))
	assert.Equal(t, "Install x@1.1.0\n", readFile(t, extra))
	assert.Equal(t, []string{"Cargo.toml", "README.md"}, h.GetVersionFiles())

	v, err := h.ReadVersion()
	require.NoError(t, err)
	assert.Equal(t, "1.1.0", v.String())
}

func TestTagOnlyWrapper(t *testing.T) {
	tagsAt := func(v string, found bool) *HandlerContext {
		return &HandlerContext{TagVersion: func() (semver.Version, bool, error) {
			if !found {
				return semver.Version{}, false, nil
			}
			return semver.MustParse(v), true, nil
		}}
	}

	t.Run("go without version files reads tags", func(t *testing.T) {
		h := TagOnly(NewGoEcosystem(t.TempDir()), tagsAt("1.4.0", true))
		v, err := h.ReadVersion()
		require.NoError(t, err)
		assert.Equal(t, "1.4.0", v.String())
		assert.Empty(t, h.GetVersionFiles())
	})

	t.Run("drift between file and tag fails", func(t *testing.T) {
		dir := t.TempDir()
		writeFile(t, dir, "package.json", `{"name":"x","version":"1.0.0"}`)
		h := TagOnly(NewNPMEcosystem(dir), tagsAt("1.2.0", true))
		_, err := h.ReadVersion()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "1.2.0")
		assert.Contains(t, err.Error(), "1.0.0")
	})

	t.Run("no tags yet adopts file version", func(t *testing.T) {
		dir := t.TempDir()
		writeFile(t, dir, "package.json", `{"name":"x","version":"1.0.0"}`)
		h := TagOnly(NewNPMEcosystem(dir), tagsAt("", false))
		v, err := h.ReadVersion()
		require.NoError(t, err)
		assert.Equal(t, "1.0.0", v.String())
	})

	t.Run("update writes nothing", func(t *testing.T) {
		dir := t.TempDir()
		p := writeFile(t, dir, "package.json", `{"name":"x","version":"1.0.0"}`)
		h := TagOnly(NewNPMEcosystem(dir), tagsAt("1.0.0", true))
		require.NoError(t, h.UpdateVersion(semver.MustParse("2.0.0")))
		assert.Equal(t, `{"name":"x","version":"1.0.0"}`, readFile(t, p))
	})
}
