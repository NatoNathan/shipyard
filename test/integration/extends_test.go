package integration

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/NatoNathan/shipyard/internal/config"
	"github.com/NatoNathan/shipyard/internal/remote"
	"github.com/NatoNathan/shipyard/internal/template"
	gogit "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ---- helpers ----------------------------------------------------------

// tlsHost serves fixed documents over https on localhost.
type tlsHost struct {
	srv   *httptest.Server
	mu    sync.Mutex
	files map[string]string
	down  bool
}

func newTLSHost(t *testing.T, files map[string]string) *tlsHost {
	t.Helper()
	h := &tlsHost{files: files}
	h.srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.mu.Lock()
		defer h.mu.Unlock()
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

func (h *tlsHost) url(p string) string { return h.srv.URL + p }

func (h *tlsHost) setDown(v bool) { h.mu.Lock(); h.down = v; h.mu.Unlock() }

type testClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *testClock) now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *testClock) advance(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

type loadEnv struct {
	opts     config.LoadOptions
	clock    *testClock
	warnings *[]string
}

func newLoadEnv(t *testing.T, h *tlsHost) loadEnv {
	t.Helper()
	clk := &testClock{t: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
	var transport http.RoundTripper
	if h != nil {
		transport = h.srv.Client().Transport
	}
	var warnings []string
	return loadEnv{
		clock:    clk,
		warnings: &warnings,
		opts: config.LoadOptions{
			Fetcher: remote.NewFetcher(remote.Options{
				Transport: transport,
				CacheDir:  t.TempDir(),
				Now:       clk.now,
				LookupEnv: func(string) (string, bool) { return "", false },
			}),
			Warner: config.NewWarner(func(m string) { warnings = append(warnings, m) }),
		},
	}
}

// newProject writes a local config (one package plus extra) and returns the project dir.
func newProject(t *testing.T, extra string) string {
	t.Helper()
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, ".shipyard"), 0o755))
	body := "packages:\n  - name: app\n    path: ./\n    ecosystem: go\n" + extra
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".shipyard", "shipyard.yaml"), []byte(body), 0o644))
	return dir
}

// gitRepo is a local repository whose files are committed on branch main.
type gitRepo struct {
	t    *testing.T
	dir  string
	repo *gogit.Repository
}

func newGitRepo(t *testing.T) *gitRepo {
	t.Helper()
	dir, err := os.MkdirTemp("", "shipyard-extends-repo-*")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	repo, err := gogit.PlainInit(dir, false)
	require.NoError(t, err)
	require.NoError(t, repo.Storer.SetReference(plumbing.NewSymbolicReference(plumbing.HEAD, plumbing.NewBranchReferenceName("main"))))
	return &gitRepo{t: t, dir: dir, repo: repo}
}

func (g *gitRepo) commit(files map[string]string) {
	g.t.Helper()
	wt, err := g.repo.Worktree()
	require.NoError(g.t, err)
	for name, content := range files {
		p := filepath.Join(g.dir, name)
		require.NoError(g.t, os.MkdirAll(filepath.Dir(p), 0o755))
		require.NoError(g.t, os.WriteFile(p, []byte(content), 0o644))
		_, err := wt.Add(name)
		require.NoError(g.t, err)
	}
	_, err = wt.Commit("c", &gogit.CommitOptions{Author: &object.Signature{Name: "T", Email: "t@example.com", When: time.Now()}})
	require.NoError(g.t, err)
}

const (
	docA = `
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
	docB = `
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
  snapshotTagTemplate: snap
`
)

// ---- merge, nesting, forms -------------------------------------------

func TestExtendsIntegration_MergePrecedenceTwoBasesAndLocal(t *testing.T) {
	h := newTLSHost(t, map[string]string{"/a.yaml": docA, "/b.yaml": docB})
	e := newLoadEnv(t, h)
	dir := newProject(t, fmt.Sprintf(`
extends:
  - %s
  - url: %s
templates:
  commitMessage:
    inline: local commit
metadata:
  fields:
    - name: team
      type: int
`, h.url("/a.yaml"), h.url("/b.yaml")))

	cfg, err := config.LoadFromDirWithOptions(dir, e.opts)
	require.NoError(t, err)

	assert.Equal(t, "builtin:default", cfg.Templates.Changelog.Source)
	assert.Equal(t, "B-{{ .Version }}", cfg.Templates.TagName.Inline)
	assert.Equal(t, "local commit", cfg.Templates.CommitMessage.Inline)

	var order []string
	for _, f := range cfg.Metadata.Fields {
		order = append(order, f.Name+":"+f.Type)
	}
	assert.Equal(t, []string{"ticket:int", "team:int", "area:string"}, order)
	assert.Empty(t, cfg.PreRelease.Stages, "prerelease is replaced wholesale")
	assert.Equal(t, "snap", cfg.PreRelease.SnapshotTagTemplate)

	assert.Equal(t, map[string]string{
		"templates.changelog":     h.url("/a.yaml"),
		"templates.tagName":       h.url("/b.yaml"),
		"templates.commitMessage": "local",
		"metadata.fields.ticket":  h.url("/b.yaml"),
		"metadata.fields.team":    "local",
		"metadata.fields.area":    h.url("/b.yaml"),
		"prerelease":              h.url("/b.yaml"),
	}, cfg.Origins())
}

func TestExtendsIntegration_NestedExtends(t *testing.T) {
	files := map[string]string{}
	h := newTLSHost(t, files)
	files["/top.yaml"] = "extends: [" + h.url("/mid.yaml") + "]\ntemplates:\n  tagName:\n    inline: top\n"
	files["/mid.yaml"] = "extends: [" + h.url("/leaf.yaml") + "]\ntemplates:\n  tagName:\n    inline: mid\n  changelog:\n    inline: mid-cl\n"
	files["/leaf.yaml"] = "templates:\n  tagName:\n    inline: leaf\n  changelog:\n    inline: leaf-cl\n  releaseNotes:\n    inline: leaf-rn\n"

	cfg, err := config.LoadFromDirWithOptions(newProject(t, "extends: ["+h.url("/top.yaml")+"]\n"), newLoadEnv(t, h).opts)
	require.NoError(t, err)
	assert.Equal(t, "top", cfg.Templates.TagName.Inline)
	assert.Equal(t, "mid-cl", cfg.Templates.Changelog.Inline)
	assert.Equal(t, "leaf-rn", cfg.Templates.ReleaseNotes.Inline)
	assert.Equal(t, []string{h.url("/leaf.yaml"), h.url("/mid.yaml"), h.url("/top.yaml")}, cfg.Resolution.Sources)
}

func TestExtendsIntegration_CycleAndDepth(t *testing.T) {
	files := map[string]string{}
	h := newTLSHost(t, files)
	files["/a.yaml"] = "extends: [" + h.url("/b.yaml") + "]\n"
	files["/b.yaml"] = "extends: [" + h.url("/a.yaml") + "]\n"
	_, err := config.LoadFromDirWithOptions(newProject(t, "extends: ["+h.url("/a.yaml")+"]\n"), newLoadEnv(t, h).opts)
	require.Error(t, err)
	assert.Contains(t, err.Error(), fmt.Sprintf("extends cycle: %s -> %s -> %s", h.url("/a.yaml"), h.url("/b.yaml"), h.url("/a.yaml")))

	for i := 1; i <= 6; i++ {
		next := ""
		if i < 6 {
			next = "extends: [" + h.url(fmt.Sprintf("/d%d.yaml", i+1)) + "]\n"
		}
		files[fmt.Sprintf("/d%d.yaml", i)] = next
	}
	_, err = config.LoadFromDirWithOptions(newProject(t, "extends: ["+h.url("/d1.yaml")+"]\n"), newLoadEnv(t, h).opts)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "deeper than 5 levels")

	delete(files, "/d6.yaml")
	files["/d5.yaml"] = ""
	_, err = config.LoadFromDirWithOptions(newProject(t, "extends: ["+h.url("/d1.yaml")+"]\n"), newLoadEnv(t, h).opts)
	require.NoError(t, err, "exactly 5 levels is allowed")
}

func TestExtendsIntegration_DisallowedKeyAndUnreachable(t *testing.T) {
	h := newTLSHost(t, map[string]string{"/bad.yaml": "packages:\n  - name: x\n    path: .\n", "/ok.yaml": docA})

	_, err := config.LoadFromDirWithOptions(newProject(t, "extends: ["+h.url("/bad.yaml")+"]\n"), newLoadEnv(t, h).opts)
	require.Error(t, err)
	assert.Contains(t, err.Error(), h.url("/bad.yaml"))
	assert.Contains(t, err.Error(), `"packages"`)

	// An unreachable source is a hard error: no fallback to the local file,
	// even though the other source works.
	_, err = config.LoadFromDirWithOptions(newProject(t, "extends: ["+h.url("/ok.yaml")+", "+h.url("/missing.yaml")+"]\n"), newLoadEnv(t, h).opts)
	require.Error(t, err)
	assert.Contains(t, err.Error(), h.url("/missing.yaml"))
}

func TestExtendsIntegration_StringAndObjectForms(t *testing.T) {
	h := newTLSHost(t, map[string]string{"/a.yaml": docA})
	repo := newGitRepo(t)
	repo.commit(map[string]string{".shipyard/shipyard.yaml": docB})
	file := filepath.Join(t.TempDir(), "c.yaml")
	require.NoError(t, os.WriteFile(file, []byte("templates:\n  releaseNotes:\n    inline: from-file\n"), 0o644))

	forms := map[string]string{
		"strings": fmt.Sprintf("extends:\n  - %s\n  - %s#.shipyard/shipyard.yaml@main\n  - %s\n", h.url("/a.yaml"), repo.dir, file),
		"objects": fmt.Sprintf("extends:\n  - url: %s\n  - git: %s\n  - file: %s\n", h.url("/a.yaml"), repo.dir, file),
	}
	for name, extends := range forms {
		t.Run(name, func(t *testing.T) {
			cfg, err := config.LoadFromDirWithOptions(newProject(t, extends), newLoadEnv(t, h).opts)
			require.NoError(t, err)
			assert.Equal(t, "builtin:default", cfg.Templates.Changelog.Source)
			assert.Equal(t, "B-{{ .Version }}", cfg.Templates.TagName.Inline, "git entry defaults to .shipyard/shipyard.yaml")
			assert.Equal(t, "from-file", cfg.Templates.ReleaseNotes.Inline)
		})
	}
}

// ---- relative template resolution ---------------------------------------

func TestExtendsIntegration_RelativeTemplates_Git(t *testing.T) {
	repo := newGitRepo(t)
	repo.commit(map[string]string{
		".shipyard/shipyard.yaml":    "templates:\n  changelog:\n    source: ./templates/c.tmpl\n",
		".shipyard/templates/c.tmpl": "git changelog",
	})
	e := newLoadEnv(t, nil)
	cfg, err := config.LoadFromDirWithOptions(newProject(t, "extends:\n  - git: "+repo.dir+"\n"), e.opts)
	require.NoError(t, err)

	assert.Equal(t, "git:"+repo.dir+"#.shipyard/templates/c.tmpl@main", cfg.Templates.Changelog.Source)
	assert.Equal(t, "git changelog", loadTemplate(t, cfg, cfg.Templates.Changelog.Source))
}

func TestExtendsIntegration_RelativeTemplates_URL(t *testing.T) {
	h := newTLSHost(t, map[string]string{
		"/cfg/shipyard.yaml": "templates:\n  changelog:\n    source: ../tmpl/c.tmpl\n",
		"/tmpl/c.tmpl":       "url changelog",
	})
	cfg, err := config.LoadFromDirWithOptions(newProject(t, "extends: ["+h.url("/cfg/shipyard.yaml")+"]\n"), newLoadEnv(t, h).opts)
	require.NoError(t, err)
	assert.Equal(t, h.url("/tmpl/c.tmpl"), cfg.Templates.Changelog.Source)
	assert.Equal(t, "url changelog", loadTemplate(t, cfg, cfg.Templates.Changelog.Source))
}

func TestExtendsIntegration_RelativeTemplates_File(t *testing.T) {
	base := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(base, "t"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(base, "t", "c.tmpl"), []byte("file changelog"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(base, "base.yaml"),
		[]byte("templates:\n  changelog:\n    source: ./t/c.tmpl\n  tagName:\n    source: builtin:default\n"), 0o644))

	// The local config lives elsewhere: the template resolves against base.yaml.
	cfg, err := config.LoadFromDirWithOptions(newProject(t, "extends: ["+filepath.Join(base, "base.yaml")+"]\n"), newLoadEnv(t, nil).opts)
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(base, "t", "c.tmpl"), cfg.Templates.Changelog.Source)
	assert.Equal(t, "builtin:default", cfg.Templates.TagName.Source, "builtins pass through")
	assert.Equal(t, "file changelog", loadTemplate(t, cfg, cfg.Templates.Changelog.Source))
}

// loadTemplate loads a template source the way the commands do.
func loadTemplate(t *testing.T, cfg *config.Config, source string) string {
	t.Helper()
	l := template.NewTemplateLoader()
	l.SetRemoteTemplates(&template.RemoteTemplates{
		Fetcher: cfg.Resolution.Fetcher,
		Sources: cfg.Resolution.TemplateSources,
	})
	content, err := l.Load(source, template.TemplateTypeChangelog)
	require.NoError(t, err)
	return content
}

// ---- stale cache (library level) ------------------------------------------

func TestExtendsIntegration_StaleCacheWarnsOnceAndValidateStyleLoadFails(t *testing.T) {
	h := newTLSHost(t, map[string]string{"/a.yaml": docA})
	e := newLoadEnv(t, h)
	dir := newProject(t, "extends: ["+h.url("/a.yaml")+"]\n")

	_, err := config.LoadFromDirWithOptions(dir, e.opts)
	require.NoError(t, err)

	h.setDown(true)
	e.clock.advance(3 * time.Hour)
	for i := 0; i < 3; i++ {
		_, err = config.LoadFromDirWithOptions(dir, e.opts)
		require.NoError(t, err)
	}
	require.Len(t, *e.warnings, 1, "one warning per source")
	assert.Contains(t, (*e.warnings)[0], h.url("/a.yaml"))

	strict := e.opts
	strict.Refresh, strict.FailOnStale = true, true
	_, err = config.LoadFromDirWithOptions(dir, strict)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "stale")
}

// ---- the real binary ------------------------------------------------------

var (
	buildOnce sync.Once
	binPath   string
	buildErr  error
)

func shipyardBinary(t *testing.T) string {
	t.Helper()
	buildOnce.Do(func() {
		dir, err := os.MkdirTemp("", "shipyard-bin-*")
		if err != nil {
			buildErr = err
			return
		}
		binPath = filepath.Join(dir, "shipyard")
		cmd := exec.Command("go", "build", "-o", binPath, "../../cmd/shipyard")
		if out, err := cmd.CombinedOutput(); err != nil {
			buildErr = fmt.Errorf("go build: %v\n%s", err, out)
		}
	})
	require.NoError(t, buildErr)
	return binPath
}

type cliResult struct {
	stdout, stderr string
	code           int
}

// runShipyard runs the binary in dir with an isolated home and cache, and
// without CI set (which would disable the cache).
func runShipyard(t *testing.T, dir, cache string, args ...string) cliResult {
	t.Helper()
	cmd := exec.Command(shipyardBinary(t), args...)
	cmd.Dir = dir
	var env []string
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "CI=") || strings.HasPrefix(kv, "HOME=") || strings.HasPrefix(kv, "XDG_CACHE_HOME=") {
			continue
		}
		env = append(env, kv)
	}
	cmd.Env = append(env, "HOME="+cache, "XDG_CACHE_HOME="+cache)
	var so, se bytes.Buffer
	cmd.Stdout, cmd.Stderr = &so, &se
	err := cmd.Run()
	res := cliResult{stdout: so.String(), stderr: se.String()}
	if ee, ok := err.(*exec.ExitError); ok {
		res.code = ee.ExitCode()
	} else {
		require.NoError(t, err)
	}
	return res
}

func TestExtendsIntegration_CLI_ConfigShowOrigins(t *testing.T) {
	repo := newGitRepo(t)
	repo.commit(map[string]string{".shipyard/shipyard.yaml": docA})
	base := filepath.Join(t.TempDir(), "b.yaml")
	require.NoError(t, os.WriteFile(base, []byte(docB), 0o644))
	dir := newProject(t, fmt.Sprintf("extends:\n  - git: %s\n  - %s\ntemplates:\n  commitMessage:\n    inline: local\n", repo.dir, base))
	cache := t.TempDir()
	gitOrigin := "git:" + repo.dir + "#.shipyard/shipyard.yaml@main"
	fileOrigin := "file:" + filepath.ToSlash(base)

	t.Run("yaml", func(t *testing.T) {
		r := runShipyard(t, dir, cache, "config", "show")
		require.Equal(t, 0, r.code, r.stderr)
		assert.Contains(t, r.stdout, "B-{{ .Version }}")
		assert.Contains(t, r.stdout, "#   templates.changelog: "+gitOrigin)
		assert.Contains(t, r.stdout, "#   templates.tagName: "+fileOrigin)
		assert.Contains(t, r.stdout, "#   templates.commitMessage: local")
		assert.Contains(t, r.stdout, "#   metadata.fields.team: "+gitOrigin)
		assert.Contains(t, r.stdout, "#   metadata.fields.area: "+fileOrigin)
		assert.Contains(t, r.stdout, "#   prerelease: "+fileOrigin)
	})

	t.Run("json keeps the config shape and adds origins", func(t *testing.T) {
		r := runShipyard(t, dir, cache, "config", "show", "--json")
		require.Equal(t, 0, r.code, r.stderr)
		var out map[string]json.RawMessage
		require.NoError(t, json.Unmarshal([]byte(r.stdout), &out))
		for _, k := range []string{"Packages", "Templates", "Metadata", "PreRelease", "origins"} {
			assert.Contains(t, out, k)
		}
		var origins map[string]string
		require.NoError(t, json.Unmarshal(out["origins"], &origins))
		assert.Equal(t, gitOrigin, origins["templates.changelog"])
		assert.Equal(t, "local", origins["templates.commitMessage"])
		assert.NotContains(t, out, "Resolution")
	})

	t.Run("local prints only the file as written and fetches nothing", func(t *testing.T) {
		require.NoError(t, os.RemoveAll(repo.dir)) // sources are gone
		r := runShipyard(t, dir, t.TempDir(), "config", "show", "--local")
		require.Equal(t, 0, r.code, r.stderr)
		assert.Contains(t, r.stdout, "extends:")
		assert.Contains(t, r.stdout, "inline: local")
		assert.NotContains(t, r.stdout, "B-{{")
		assert.NotContains(t, r.stdout, "# Origins")
	})
}

func TestExtendsIntegration_CLI_StaleCacheAndValidate(t *testing.T) {
	repo := newGitRepo(t)
	repo.commit(map[string]string{".shipyard/shipyard.yaml": docA})
	dir := newProject(t, "extends:\n  - git: "+repo.dir+"\n")
	cache := t.TempDir()
	origin := "git:" + repo.dir + "#.shipyard/shipyard.yaml@main"

	// Unreachable and never cached: a hard error naming the source.
	other := newProject(t, "extends:\n  - git: "+filepath.Join(t.TempDir(), "nope")+"\n")
	r := runShipyard(t, other, t.TempDir(), "status")
	assert.NotEqual(t, 0, r.code)
	assert.Contains(t, r.stderr, "nope")

	// Populate the cache, then make the source unreachable.
	r = runShipyard(t, dir, cache, "validate")
	require.Equal(t, 0, r.code, r.stdout+r.stderr)
	require.NoError(t, os.RemoveAll(repo.dir))

	// Within the TTL the cache is used silently.
	r = runShipyard(t, dir, cache, "config", "show")
	require.Equal(t, 0, r.code, r.stderr)
	assert.NotContains(t, r.stderr, "warning")

	// A forced refresh falls back to the stale copy, with a warning on stderr.
	r = runShipyard(t, dir, cache, "config", "show", "--refresh-config")
	require.Equal(t, 0, r.code, r.stderr)
	assert.Equal(t, 1, strings.Count(r.stderr, "warning:"), r.stderr)
	assert.Contains(t, r.stderr, origin)
	assert.Contains(t, r.stdout, "A-{{ .Version }}")

	// validate always refetches and treats the stale copy as a failure.
	r = runShipyard(t, dir, cache, "validate")
	assert.NotEqual(t, 0, r.code)
	assert.Contains(t, r.stdout+r.stderr, "stale")
	assert.Contains(t, r.stdout+r.stderr, origin)

}
