package config

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/NatoNathan/shipyard/internal/remote"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// host is a local https server serving fixed documents.
type host struct {
	srv   *httptest.Server
	mu    sync.Mutex
	files map[string]string
	down  bool
	auth  map[string]string // path -> Authorization header of the last request
}

func newHost(t *testing.T, files map[string]string) *host {
	t.Helper()
	h := &host{files: files, auth: map[string]string{}}
	h.srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.mu.Lock()
		defer h.mu.Unlock()
		h.auth[r.URL.Path] = r.Header.Get("Authorization")
		body, ok := h.files[r.URL.Path]
		if h.down || !ok {
			http.Error(w, "unavailable", http.StatusInternalServerError)
			return
		}
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(h.srv.Close)
	return h
}

func (h *host) url(p string) string { return h.srv.URL + p }
func (h *host) setDown(v bool)      { h.mu.Lock(); h.down = v; h.mu.Unlock() }
func (h *host) authOf(p string) string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.auth[p]
}

type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) Now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *clock) Advance(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

// env wires a fetcher (TLS transport, temp cache, fake clock and environment)
// and a warner that records what would be printed.
type env struct {
	cacheDir string
	opts     LoadOptions
	clock    *clock
	warnings *[]string
}

func newEnv(t *testing.T, h *host, vars map[string]string) env {
	t.Helper()
	c := &clock{t: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
	var warnings []string
	cacheDir := t.TempDir()
	f := remote.NewFetcher(remote.Options{
		Transport: h.srv.Client().Transport,
		CacheDir:  cacheDir,
		Now:       c.Now,
		LookupEnv: func(k string) (string, bool) { v, ok := vars[k]; return v, ok },
	})
	return env{
		cacheDir: cacheDir,
		opts:     LoadOptions{Fetcher: f, Warner: NewWarner(func(m string) { warnings = append(warnings, m) })},
		clock:    c,
		warnings: &warnings,
	}
}

// project writes a local config with one package and the given extra YAML.
func project(t *testing.T, extra string) string {
	t.Helper()
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, ".shipyard"), 0o755))
	body := "packages:\n  - name: app\n    path: ./\n    ecosystem: go\n" + extra
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".shipyard", "shipyard.yaml"), []byte(body), 0o644))
	return dir
}

const baseA = `
templates:
  changelog:
    source: builtin:default
  tagName:
    inline: "A-{{ .Version }}"
metadata:
  fields:
    - name: ticket
      type: string
      required: true
    - name: team
      type: string
prerelease:
  stages:
    - name: alpha
      order: 1
`

const baseB = `
templates:
  tagName:
    inline: "B-{{ .Version }}"
  commitMessage:
    inline: "B commit"
metadata:
  fields:
    - name: ticket
      type: int
    - name: area
      type: string
prerelease:
  snapshotTagTemplate: "snap"
`

func TestLoad_MergePrecedence(t *testing.T) {
	h := newHost(t, map[string]string{"/a.yaml": baseA, "/b.yaml": baseB})
	e := newEnv(t, h, nil)
	dir := project(t, fmt.Sprintf(`
extends:
  - %s
  - url: %s
templates:
  commitMessage:
    inline: "local commit"
metadata:
  fields:
    - name: team
      type: int
`, h.url("/a.yaml"), h.url("/b.yaml")))

	cfg, err := LoadFromDirWithOptions(dir, e.opts)
	require.NoError(t, err)
	a, b := h.url("/a.yaml"), h.url("/b.yaml")

	// templates: per slot, later base over earlier, local over all
	assert.Equal(t, "builtin:default", cfg.Templates.Changelog.Source)
	assert.Equal(t, "B-{{ .Version }}", cfg.Templates.TagName.Inline)
	assert.Equal(t, "local commit", cfg.Templates.CommitMessage.Inline)
	assert.Nil(t, cfg.Templates.ReleaseNotes)

	// metadata: by name; lower fields first, then new ones
	var names []string
	types := map[string]string{}
	for _, f := range cfg.Metadata.Fields {
		names = append(names, f.Name)
		types[f.Name] = f.Type
	}
	assert.Equal(t, []string{"ticket", "team", "area"}, names)
	assert.Equal(t, map[string]string{"ticket": "int", "team": "int", "area": "string"}, types)
	assert.False(t, cfg.Metadata.Fields[0].Required, "a replaced field is replaced entirely, not merged")

	// prerelease: wholesale from the highest config that defines any
	assert.Empty(t, cfg.PreRelease.Stages)
	assert.Equal(t, "snap", cfg.PreRelease.SnapshotTagTemplate)

	assert.Equal(t, map[string]string{
		"templates.changelog":     a,
		"templates.tagName":       b,
		"templates.commitMessage": OriginLocal,
		"metadata.fields.ticket":  b,
		"metadata.fields.team":    OriginLocal,
		"metadata.fields.area":    b,
		"prerelease":              b,
	}, cfg.Origins())
	assert.Equal(t, []string{a, b}, cfg.Resolution.Sources)
	assert.Empty(t, *e.warnings)
}

func TestLoad_LocalWinsPerPackageTemplatesStayLocal(t *testing.T) {
	h := newHost(t, map[string]string{"/a.yaml": baseA})
	e := newEnv(t, h, nil)
	dir := project(t, fmt.Sprintf("extends: [%q]\n", h.url("/a.yaml")))
	cfg, err := LoadFromDirWithOptions(dir, e.opts)
	require.NoError(t, err)
	assert.Nil(t, cfg.Packages[0].Templates)
}

func TestLoad_NestedExtends(t *testing.T) {
	h := newHost(t, map[string]string{
		"/mid.yaml": "extends:\n  - " + "BASE" + "\ntemplates:\n  tagName:\n    inline: mid\n",
		"/base.yaml": `
templates:
  tagName:
    inline: base
  changelog:
    inline: base-changelog
`,
	})
	h.files["/mid.yaml"] = strings.Replace(h.files["/mid.yaml"], "BASE", h.url("/base.yaml"), 1)
	e := newEnv(t, h, nil)
	dir := project(t, "extends: ["+h.url("/mid.yaml")+"]\n")

	cfg, err := LoadFromDirWithOptions(dir, e.opts)
	require.NoError(t, err)
	assert.Equal(t, "mid", cfg.Templates.TagName.Inline, "a config overrides its own bases")
	assert.Equal(t, "base-changelog", cfg.Templates.Changelog.Inline)
	assert.Equal(t, []string{h.url("/base.yaml"), h.url("/mid.yaml")}, cfg.Resolution.Sources, "bases are applied beneath")
}

func TestLoad_CycleAndDepth(t *testing.T) {
	t.Run("cycle", func(t *testing.T) {
		files := map[string]string{}
		h := newHost(t, files)
		files["/a.yaml"] = "extends: [" + h.url("/b.yaml") + "]\n"
		files["/b.yaml"] = "extends: [" + h.url("/a.yaml") + "]\n"
		e := newEnv(t, h, nil)
		_, err := LoadFromDirWithOptions(project(t, "extends: ["+h.url("/a.yaml")+"]\n"), e.opts)
		require.Error(t, err)
		want := fmt.Sprintf("extends cycle: %s -> %s -> %s", h.url("/a.yaml"), h.url("/b.yaml"), h.url("/a.yaml"))
		assert.Contains(t, err.Error(), want)
	})

	chain := func(t *testing.T, n int) (*host, string) {
		files := map[string]string{}
		h := newHost(t, files)
		for i := 1; i <= n; i++ {
			next := ""
			if i < n {
				next = "extends: [" + h.url(fmt.Sprintf("/c%d.yaml", i+1)) + "]\n"
			}
			files[fmt.Sprintf("/c%d.yaml", i)] = next + "templates:\n  tagName:\n    inline: c" + fmt.Sprint(i) + "\n"
		}
		return h, "extends: [" + h.url("/c1.yaml") + "]\n"
	}

	t.Run("depth 5 is allowed", func(t *testing.T) {
		h, local := chain(t, 5)
		cfg, err := LoadFromDirWithOptions(project(t, local), newEnv(t, h, nil).opts)
		require.NoError(t, err)
		assert.Equal(t, "c1", cfg.Templates.TagName.Inline)
	})
	t.Run("depth 6 is an error", func(t *testing.T) {
		h, local := chain(t, 6)
		_, err := LoadFromDirWithOptions(project(t, local), newEnv(t, h, nil).opts)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "deeper than 5 levels")
		assert.Contains(t, err.Error(), h.url("/c6.yaml"))
	})
}

func TestLoad_DisallowedKeys(t *testing.T) {
	for _, key := range []string{"packages", "consignments", "history", "github", "bogus"} {
		t.Run(key, func(t *testing.T) {
			h := newHost(t, map[string]string{"/r.yaml": key + ": {}\n"})
			_, err := LoadFromDirWithOptions(project(t, "extends: ["+h.url("/r.yaml")+"]\n"), newEnv(t, h, nil).opts)
			require.Error(t, err)
			assert.Contains(t, err.Error(), h.url("/r.yaml"))
			assert.Contains(t, err.Error(), fmt.Sprintf("%q", key))
		})
	}
}

func TestLoad_RemoteConfigNeedsNoPackages(t *testing.T) {
	h := newHost(t, map[string]string{"/r.yaml": "templates:\n  changelog:\n    inline: x\n"})
	// the local config has no packages, so the merged one is invalid
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, ".shipyard"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".shipyard", "shipyard.yaml"), []byte("extends: ["+h.url("/r.yaml")+"]\n"), 0o644))
	_, err := LoadFromDirWithOptions(dir, newEnv(t, h, nil).opts)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "at least one package")
}

func TestLoad_FailuresAreHardErrors(t *testing.T) {
	cases := map[string]struct {
		body    string
		down    bool
		wantErr string
	}{
		"unreachable":    {down: true, wantErr: "remote config"},
		"parse error":    {body: "templates: [unclosed\n", wantErr: "failed to parse"},
		"unknown key":    {body: "templates:\n  changelog:\n    sauce: x\n", wantErr: "sauce"},
		"bad prerelease": {body: "prerelease:\n  stages:\n    - name: a\n      order: 1\n    - name: a\n      order: 2\n", wantErr: "duplicate stage name"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			h := newHost(t, map[string]string{"/r.yaml": tc.body})
			h.setDown(tc.down)
			_, err := LoadFromDirWithOptions(project(t, "extends: ["+h.url("/r.yaml")+"]\n"), newEnv(t, h, nil).opts)
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.wantErr)
			assert.Contains(t, err.Error(), h.url("/r.yaml"))
		})
	}
}

func TestLoad_FormatByExtension(t *testing.T) {
	h := newHost(t, map[string]string{
		"/c.json": `{"templates": {"changelog": {"inline": "json"}}}`,
		"/c.toml": "[templates.changelog]\ninline = \"toml\"\n",
		"/c.yml":  "templates:\n  changelog:\n    inline: yml\n",
		"/noext":  "templates:\n  changelog:\n    inline: noext\n",
	})
	for p, want := range map[string]string{"/c.json": "json", "/c.toml": "toml", "/c.yml": "yml", "/noext": "noext"} {
		t.Run(p, func(t *testing.T) {
			cfg, err := LoadFromDirWithOptions(project(t, "extends: ["+h.url(p)+"]\n"), newEnv(t, h, nil).opts)
			require.NoError(t, err)
			assert.Equal(t, want, cfg.Templates.Changelog.Inline)
		})
	}
}

func TestLoad_StaleCacheWarnsOncePerSource(t *testing.T) {
	h := newHost(t, map[string]string{"/a.yaml": baseA})
	e := newEnv(t, h, nil)
	dir := project(t, "extends: ["+h.url("/a.yaml")+"]\n")

	_, err := LoadFromDirWithOptions(dir, e.opts)
	require.NoError(t, err)
	assert.Empty(t, *e.warnings)

	h.setDown(true)
	e.clock.Advance(2 * time.Hour)
	for i := 0; i < 3; i++ {
		cfg, err := LoadFromDirWithOptions(dir, e.opts)
		require.NoError(t, err, "a stale copy is still usable")
		assert.Equal(t, "builtin:default", cfg.Templates.Changelog.Source)
	}
	require.Len(t, *e.warnings, 1)
	assert.Contains(t, (*e.warnings)[0], h.url("/a.yaml"))
	assert.Contains(t, (*e.warnings)[0], "cached copy")

	t.Run("FailOnStale", func(t *testing.T) {
		o := e.opts
		o.FailOnStale, o.Refresh = true, true
		_, err := LoadFromDirWithOptions(dir, o)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "stale")
	})
}

func TestLoad_FreshCacheAvoidsRefetchAndRefreshForces(t *testing.T) {
	h := newHost(t, map[string]string{"/a.yaml": "templates:\n  changelog:\n    inline: v1\n"})
	e := newEnv(t, h, nil)
	dir := project(t, "extends: ["+h.url("/a.yaml")+"]\n")
	cfg, err := LoadFromDirWithOptions(dir, e.opts)
	require.NoError(t, err)
	assert.Equal(t, "v1", cfg.Templates.Changelog.Inline)

	h.mu.Lock()
	h.files["/a.yaml"] = "templates:\n  changelog:\n    inline: v2\n"
	h.mu.Unlock()

	cfg, err = LoadFromDirWithOptions(dir, e.opts)
	require.NoError(t, err)
	assert.Equal(t, "v1", cfg.Templates.Changelog.Inline, "fresh cache is used")

	o := e.opts
	o.Refresh = true
	cfg, err = LoadFromDirWithOptions(dir, o)
	require.NoError(t, err)
	assert.Equal(t, "v2", cfg.Templates.Changelog.Inline)
}

func TestLoad_SetRefreshRemote(t *testing.T) {
	h := newHost(t, map[string]string{"/a.yaml": "templates:\n  changelog:\n    inline: v1\n"})
	e := newEnv(t, h, nil)
	dir := project(t, "extends: ["+h.url("/a.yaml")+"]\n")
	_, err := LoadFromDirWithOptions(dir, e.opts)
	require.NoError(t, err)
	h.mu.Lock()
	h.files["/a.yaml"] = "templates:\n  changelog:\n    inline: v2\n"
	h.mu.Unlock()

	SetRefreshRemote(true)
	t.Cleanup(func() { SetRefreshRemote(false) })
	cfg, err := LoadFromDirWithOptions(dir, e.opts)
	require.NoError(t, err)
	assert.Equal(t, "v2", cfg.Templates.Changelog.Inline)
	assert.True(t, cfg.Resolution.Refresh)
}

func TestLoad_Checksum(t *testing.T) {
	h := newHost(t, map[string]string{"/a.yaml": baseA})
	sum := sha256Hex(baseA)
	t.Run("match", func(t *testing.T) {
		dir := project(t, fmt.Sprintf("extends:\n  - url: %s\n    checksum: sha256:%s\n", h.url("/a.yaml"), sum))
		_, err := LoadFromDirWithOptions(dir, newEnv(t, h, nil).opts)
		require.NoError(t, err)
	})
	t.Run("mismatch", func(t *testing.T) {
		dir := project(t, fmt.Sprintf("extends:\n  - url: %s\n    checksum: sha256:%s\n", h.url("/a.yaml"), strings.Repeat("0", 64)))
		_, err := LoadFromDirWithOptions(dir, newEnv(t, h, nil).opts)
		require.ErrorIs(t, err, remote.ErrChecksumMismatch)
		assert.Contains(t, err.Error(), h.url("/a.yaml"))
	})
	t.Run("other algorithm", func(t *testing.T) {
		dir := project(t, fmt.Sprintf("extends:\n  - url: %s\n    checksum: md5:%s\n", h.url("/a.yaml"), strings.Repeat("0", 32)))
		_, err := LoadFromDirWithOptions(dir, newEnv(t, h, nil).opts)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "only sha256:")
	})
}

func TestLoad_Auth(t *testing.T) {
	const token = "s3cr3t-token-value"
	h := newHost(t, map[string]string{"/a.yaml": baseA, "/open.yaml": baseB})

	t.Run("token is sent only when auth is set", func(t *testing.T) {
		e := newEnv(t, h, map[string]string{"MY_TOKEN": token})
		dir := project(t, fmt.Sprintf("extends:\n  - url: %s\n    auth: MY_TOKEN\n  - %s\n", h.url("/a.yaml"), h.url("/open.yaml")))
		_, err := LoadFromDirWithOptions(dir, e.opts)
		require.NoError(t, err)
		assert.Contains(t, h.authOf("/a.yaml"), token)
		assert.Empty(t, h.authOf("/open.yaml"))
	})

	t.Run("unset variable is an error that does not leak anything", func(t *testing.T) {
		e := newEnv(t, h, nil)
		dir := project(t, fmt.Sprintf("extends:\n  - url: %s\n    auth: MY_TOKEN\n", h.url("/a.yaml")))
		_, err := LoadFromDirWithOptions(dir, e.opts)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "MY_TOKEN")
	})

	t.Run("a token pasted into auth is rejected without echoing it", func(t *testing.T) {
		e := newEnv(t, h, nil)
		dir := project(t, fmt.Sprintf("extends:\n  - url: %s\n    auth: ghp_abc-123.xyz\n", h.url("/a.yaml")))
		_, err := LoadFromDirWithOptions(dir, e.opts)
		require.Error(t, err)
		assert.NotContains(t, err.Error(), "ghp_abc")
		assert.Contains(t, err.Error(), "NAME of an environment variable")
	})

	t.Run("token is not stored in the cache", func(t *testing.T) {
		e := newEnv(t, h, map[string]string{"MY_TOKEN": token})
		dir := project(t, fmt.Sprintf("extends:\n  - url: %s\n    auth: MY_TOKEN\n", h.url("/a.yaml")))
		_, err := LoadFromDirWithOptions(dir, e.opts)
		require.NoError(t, err)
		cacheDir := cacheDirOf(t, e)
		found := 0
		_ = filepath.Walk(cacheDir, func(p string, info os.FileInfo, err error) error {
			if err == nil && !info.IsDir() {
				found++
				data, _ := os.ReadFile(p)
				assert.NotContains(t, string(data), token)
			}
			return nil
		})
		assert.Positive(t, found)
	})
}

func TestLoad_NestedAuth(t *testing.T) {
	const token = "s3cr3t-token-value"

	t.Run("a remote config may not set auth on its own bases", func(t *testing.T) {
		h := newHost(t, map[string]string{"/base.yaml": baseA})
		h.files["/mid.yaml"] = fmt.Sprintf("extends:\n  - url: %s\n    auth: OTHER_SECRET\n", h.url("/base.yaml"))
		e := newEnv(t, h, map[string]string{"OTHER_SECRET": token})
		dir := project(t, "extends: ["+h.url("/mid.yaml")+"]\n")

		_, err := LoadFromDirWithOptions(dir, e.opts)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "auth is not allowed in a remote config")
		assert.NotContains(t, err.Error(), token)
		assert.Empty(t, h.authOf("/base.yaml"), "the base must not have been requested with a token")
	})

	t.Run("bases on the same host inherit the parent's auth", func(t *testing.T) {
		h := newHost(t, map[string]string{"/base.yaml": baseA})
		h.files["/mid.yaml"] = "extends: [" + h.url("/base.yaml") + "]\n"
		e := newEnv(t, h, map[string]string{"MY_TOKEN": token})
		dir := project(t, fmt.Sprintf("extends:\n  - url: %s\n    auth: MY_TOKEN\n", h.url("/mid.yaml")))

		_, err := LoadFromDirWithOptions(dir, e.opts)
		require.NoError(t, err)
		assert.Contains(t, h.authOf("/mid.yaml"), token)
		assert.Contains(t, h.authOf("/base.yaml"), token)
	})

	t.Run("bases on another host get no auth", func(t *testing.T) {
		parent, err := remote.NewURLSource("https://a.example.com/mid.yaml")
		require.NoError(t, err)
		other, err := remote.NewURLSource("https://b.example.com/base.yaml")
		require.NoError(t, err)
		assert.False(t, sameHost(parent, other))
	})
}

func TestLoad_StringAndObjectForms(t *testing.T) {
	h := newHost(t, map[string]string{"/a.yaml": baseA, "/b.yaml": baseB})
	for name, extends := range map[string]string{
		"single string":     "extends: " + h.url("/a.yaml") + "\n",
		"list of strings":   "extends:\n  - " + h.url("/a.yaml") + "\n",
		"object":            "extends:\n  - url: " + h.url("/a.yaml") + "\n",
		"mixed":             "extends:\n  - " + h.url("/b.yaml") + "\n  - url: " + h.url("/a.yaml") + "\n",
		"yaml flow strings": "extends: [" + h.url("/a.yaml") + "]\n",
	} {
		t.Run(name, func(t *testing.T) {
			cfg, err := LoadFromDirWithOptions(project(t, extends), newEnv(t, h, nil).opts)
			require.NoError(t, err)
			assert.Equal(t, "builtin:default", cfg.Templates.Changelog.Source)
			require.NotEmpty(t, cfg.Extends)
		})
	}
}

func TestLoad_FileEntriesResolveRelativeToContainingConfig(t *testing.T) {
	dir := project(t, "extends:\n  - ./bases/one.yaml\n  - file: bases/two.yaml\n")
	bases := filepath.Join(dir, ".shipyard", "bases")
	require.NoError(t, os.MkdirAll(bases, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(bases, "one.yaml"),
		[]byte("extends: [../shared/zero.yaml]\ntemplates:\n  tagName:\n    inline: one\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(bases, "two.yaml"), []byte("templates:\n  changelog:\n    inline: two\n"), 0o644))
	shared := filepath.Join(dir, ".shipyard", "shared")
	require.NoError(t, os.MkdirAll(shared, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(shared, "zero.yaml"), []byte("templates:\n  releaseNotes:\n    inline: zero\n"), 0o644))

	cfg, err := LoadFromDirWithOptions(dir, LoadOptions{})
	require.NoError(t, err)
	assert.Equal(t, "one", cfg.Templates.TagName.Inline)
	assert.Equal(t, "two", cfg.Templates.Changelog.Inline)
	assert.Equal(t, "zero", cfg.Templates.ReleaseNotes.Inline)
}

func TestLoad_RemoteConfigMayNotReferenceLocalFiles(t *testing.T) {
	h := newHost(t, map[string]string{"/a.yaml": "extends: [./other.yaml]\n"})
	_, err := LoadFromDirWithOptions(project(t, "extends: ["+h.url("/a.yaml")+"]\n"), newEnv(t, h, nil).opts)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "file entries are only allowed")
}

func TestLoadLocal_DoesNotResolve(t *testing.T) {
	// an unreachable source does not matter when loading the local file only
	dir := project(t, "extends: [https://127.0.0.1:1/never.yaml]\ntemplates:\n  changelog:\n    inline: mine\n")
	cfg, err := LoadLocalFromDir(dir)
	require.NoError(t, err)
	assert.Equal(t, "mine", cfg.Templates.Changelog.Inline)
	require.Len(t, cfg.Extends, 1)
	assert.Equal(t, "https://127.0.0.1:1/never.yaml", cfg.Extends[0].URL)
	assert.Nil(t, cfg.Resolution)
}

func TestWriteConfig_RefusesMergedConfig(t *testing.T) {
	h := newHost(t, map[string]string{"/a.yaml": baseA})
	cfg, err := LoadFromDirWithOptions(project(t, "extends: ["+h.url("/a.yaml")+"]\n"), newEnv(t, h, nil).opts)
	require.NoError(t, err)
	assert.Error(t, WriteConfig(cfg, filepath.Join(t.TempDir(), "x.yaml")))
}

func TestOrigins_NoExtends(t *testing.T) {
	cfg, err := LoadFromDirWithOptions(project(t, "templates:\n  changelog:\n    inline: x\nmetadata:\n  fields:\n    - name: f\n"), LoadOptions{})
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"templates.changelog": OriginLocal, "metadata.fields.f": OriginLocal}, cfg.Origins())
}

func TestRewriteTemplateSource(t *testing.T) {
	git, err := remote.NewGitSource("https://github.com/org/cfg", ".shipyard/shipyard.yaml", "v1")
	require.NoError(t, err)
	git.TokenEnv = "TOK"
	web, err := remote.NewURLSource("https://example.com/cfg/dir/shipyard.yaml")
	require.NoError(t, err)
	file, err := remote.NewFileSource("/etc/shipyard/base/shipyard.yaml")
	require.NoError(t, err)

	cases := []struct {
		name     string
		cfg      remote.Source
		in       string
		want     string
		wantHint string // canonical of the hint, "" for none
		wantTok  string
	}{
		{"git relative", git, "./templates/x.tmpl", "git:https://github.com/org/cfg#.shipyard/templates/x.tmpl@v1", "git:https://github.com/org/cfg#.shipyard/templates/x.tmpl@v1", "TOK"},
		{"git relative up", git, "../t/x.tmpl", "git:https://github.com/org/cfg#t/x.tmpl@v1", "git:https://github.com/org/cfg#t/x.tmpl@v1", "TOK"},
		{"git bare name is a file path", git, "x.tmpl", "git:https://github.com/org/cfg#.shipyard/x.tmpl@v1", "git:https://github.com/org/cfg#.shipyard/x.tmpl@v1", "TOK"},
		{"git file: prefix relative", git, "file:./x.tmpl", "git:https://github.com/org/cfg#.shipyard/x.tmpl@v1", "git:https://github.com/org/cfg#.shipyard/x.tmpl@v1", "TOK"},
		{"url relative", web, "../tmpl/x.tmpl", "https://example.com/cfg/tmpl/x.tmpl", "https://example.com/cfg/tmpl/x.tmpl", ""},
		{"url sibling", web, "x.tmpl", "https://example.com/cfg/dir/x.tmpl", "https://example.com/cfg/dir/x.tmpl", ""},
		{"file relative", file, "./t/x.tmpl", "/etc/shipyard/base/t/x.tmpl", "", ""},
		{"builtin passes", git, "builtin:default", "builtin:default", "", ""},
		{"changelog alias passes", git, "changelog", "changelog", "", ""},
		{"release-notes alias passes", web, "release-notes", "release-notes", "", ""},
		{"inline passes", git, "line1\nline2", "line1\nline2", "", ""},
		{"absolute path passes", git, "/opt/x.tmpl", "/opt/x.tmpl", "", ""},
		{"file: absolute passes", git, "file:/opt/x.tmpl", "file:/opt/x.tmpl", "", ""},
		{"qualified git passes, same host inherits auth", git, "git:https://github.com/other/repo#a.tmpl@main", "git:https://github.com/other/repo#a.tmpl@main", "git:https://github.com/other/repo#a.tmpl@main", "TOK"},
		{"qualified git on another host gets no auth", git, "git:https://gitlab.com/o/r#a.tmpl@main", "git:https://gitlab.com/o/r#a.tmpl@main", "git:https://gitlab.com/o/r#a.tmpl@main", ""},
		{"qualified https passes", web, "https://other.example/x.tmpl", "https://other.example/x.tmpl", "https://other.example/x.tmpl", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, hint, err := rewriteTemplateSource(tc.cfg, tc.in)
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
			if tc.wantHint == "" {
				assert.Nil(t, hint)
				return
			}
			require.NotNil(t, hint)
			assert.Equal(t, tc.wantHint, hint.Canonical())
			assert.Equal(t, tc.wantTok, hint.TokenEnv)
		})
	}

	t.Run("escaping the repository is an error", func(t *testing.T) {
		_, _, err := rewriteTemplateSource(git, "../../../x.tmpl")
		require.Error(t, err)
	})
}

func TestLoad_RemoteTemplatesAreRegisteredOnlyWhenTheyWin(t *testing.T) {
	h := newHost(t, map[string]string{
		"/dir/a.yaml": "templates:\n  changelog:\n    source: ./c.tmpl\n  tagName:\n    source: ./t.tmpl\n",
	})
	e := newEnv(t, h, map[string]string{"TOK": "v"})
	dir := project(t, fmt.Sprintf("extends:\n  - url: %s\n    auth: TOK\ntemplates:\n  tagName:\n    source: ./mine.tmpl\n", h.url("/dir/a.yaml")))
	cfg, err := LoadFromDirWithOptions(dir, e.opts)
	require.NoError(t, err)

	assert.Equal(t, h.url("/dir/c.tmpl"), cfg.Templates.Changelog.Source)
	assert.Equal(t, "./mine.tmpl", cfg.Templates.TagName.Source, "local sources are left alone")
	require.Len(t, cfg.Resolution.TemplateSources, 1)
	hint := cfg.Resolution.TemplateSources[h.url("/dir/c.tmpl")]
	assert.Equal(t, "TOK", hint.TokenEnv, "templates inherit the auth of their config")
}

func sha256Hex(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }

// cacheDirOf is the fetcher's cache directory; the fetcher does not expose it,
// so the tests that inspect it keep their own handle.
func cacheDirOf(t *testing.T, e env) string {
	t.Helper()
	require.NotEmpty(t, e.cacheDir)
	return e.cacheDir
}
