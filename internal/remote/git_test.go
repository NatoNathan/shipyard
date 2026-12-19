package remote

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testRepo is a local git repository served over go-git's file transport.
type testRepo struct {
	t    *testing.T
	dir  string
	repo *git.Repository
}

func newTestRepo(t *testing.T) *testRepo {
	dir, err := os.MkdirTemp("", "shipyard-remote-repo-*")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	repo, err := git.PlainInit(dir, false)
	require.NoError(t, err)
	require.NoError(t, repo.Storer.SetReference(plumbing.NewSymbolicReference(plumbing.HEAD, plumbing.NewBranchReferenceName("main"))))
	return &testRepo{t: t, dir: dir, repo: repo}
}

func (r *testRepo) commit(files map[string]string) plumbing.Hash {
	r.t.Helper()
	wt, err := r.repo.Worktree()
	require.NoError(r.t, err)
	for name, content := range files {
		p := filepath.Join(r.dir, name)
		require.NoError(r.t, os.MkdirAll(filepath.Dir(p), 0o755))
		require.NoError(r.t, os.WriteFile(p, []byte(content), 0o644))
		_, err := wt.Add(name)
		require.NoError(r.t, err)
	}
	h, err := wt.Commit("c", &git.CommitOptions{Author: &object.Signature{Name: "T", Email: "t@example.com", When: time.Now()}})
	require.NoError(r.t, err)
	return h
}

func (r *testRepo) branch(name string, at plumbing.Hash) {
	require.NoError(r.t, r.repo.Storer.SetReference(plumbing.NewHashReference(plumbing.NewBranchReferenceName(name), at)))
}

func (r *testRepo) lightTag(name string, at plumbing.Hash) {
	_, err := r.repo.CreateTag(name, at, nil)
	require.NoError(r.t, err)
}

func (r *testRepo) annotatedTag(name string, at plumbing.Hash) {
	_, err := r.repo.CreateTag(name, at, &git.CreateTagOptions{Message: "rel", Tagger: &object.Signature{Name: "T", Email: "t@example.com", When: time.Now()}})
	require.NoError(r.t, err)
}

// deleteBranchKeep detaches the commit from every branch, leaving it
// unreachable from any advertised ref.
func (r *testRepo) dropBranch(name string) {
	require.NoError(r.t, r.repo.Storer.RemoveReference(plumbing.NewBranchReferenceName(name)))
}

func (r *testRepo) allowAnySHA1() {
	r.t.Helper()
	out, err := exec.Command("git", "-C", r.dir, "config", "uploadpack.allowAnySHA1InWant", "true").CombinedOutput()
	require.NoError(r.t, err, string(out))
}

func (r *testRepo) src(path, ref string) Source {
	r.t.Helper()
	s, err := NewGitSource(r.dir, path, ref)
	require.NoError(r.t, err)
	return s
}

func fetchGit(t *testing.T, s Source) (string, error) {
	t.Helper()
	res, err := NewFetcher(Options{}).Fetch(context.Background(), s, FetchOptions{})
	if err != nil {
		return "", err
	}
	return string(res.Content), nil
}

func TestFetchGitRefs(t *testing.T) {
	r := newTestRepo(t)
	c1 := r.commit(map[string]string{"cfg/a.tmpl": "one"})
	r.lightTag("v1", c1)
	r.annotatedTag("v1-annotated", c1)
	c2 := r.commit(map[string]string{"cfg/a.tmpl": "two"})
	r.branch("feature/x", c2)
	// "ambig" is both a branch (c2) and a tag (c1): the branch wins.
	r.branch("ambig", c2)
	r.lightTag("ambig", c1)
	r.lightTag("only-tag", c1)
	require.NoError(t, r.repo.Storer.SetReference(plumbing.NewHashReference("refs/notes/extra", c1)))

	tests := []struct {
		name string
		ref  string
		want string
	}{
		{"default branch", "main", "two"},
		{"branch with slash", "feature/x", "two"},
		{"lightweight tag", "v1", "one"},
		{"annotated tag", "v1-annotated", "one"},
		{"tag only", "only-tag", "one"},
		{"ambiguous prefers branch", "ambig", "two"},
		{"refs/tags", "refs/tags/v1", "one"},
		{"refs/heads", "refs/heads/main", "two"},
		{"full hash, older commit (reachable fallback)", c1.String(), "one"},
		{"full hash, head", c2.String(), "two"},
		{"upper-case full hash", strings.ToUpper(c1.String()), "one"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := fetchGit(t, r.src("cfg/a.tmpl", tt.ref))
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}

	t.Run("unknown ref", func(t *testing.T) {
		_, err := fetchGit(t, r.src("cfg/a.tmpl", "nope"))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "no such branch or tag")
	})
	t.Run("unknown hash", func(t *testing.T) {
		_, err := fetchGit(t, r.src("cfg/a.tmpl", strings.Repeat("ab", 20)))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not found")
	})
	t.Run("missing file", func(t *testing.T) {
		_, err := fetchGit(t, r.src("cfg/missing.tmpl", "main"))
		require.Error(t, err)
	})
}

func TestFetchGitCommitHashStrategies(t *testing.T) {
	ctx := context.Background()

	t.Run("direct depth-1 fetch when the server allows it", func(t *testing.T) {
		r := newTestRepo(t)
		c1 := r.commit(map[string]string{"a": "one"})
		r.commit(map[string]string{"a": "two"})
		r.allowAnySHA1()

		dir := t.TempDir()
		require.NoError(t, fetchCommitDirect(ctx, dir, r.dir, c1.String(), nil))
		b, err := os.ReadFile(filepath.Join(dir, "a"))
		require.NoError(t, err)
		assert.Equal(t, "one", string(b))

		got, err := fetchGit(t, r.src("a", c1.String()))
		require.NoError(t, err)
		assert.Equal(t, "one", got)
	})

	t.Run("direct fetch is refused by default servers, fallback clone covers reachable commits", func(t *testing.T) {
		r := newTestRepo(t)
		c1 := r.commit(map[string]string{"a": "one"})
		r.commit(map[string]string{"a": "two"})

		err := fetchCommitDirect(ctx, t.TempDir(), r.dir, c1.String(), nil)
		require.Error(t, err, "default upload-pack does not serve non-tip hashes")

		got, err := fetchGit(t, r.src("a", c1.String()))
		require.NoError(t, err)
		assert.Equal(t, "one", got)
	})

	t.Run("commit unreachable from any ref cannot be fetched without server support", func(t *testing.T) {
		r := newTestRepo(t)
		r.commit(map[string]string{"a": "base"})
		orphan := r.commit(map[string]string{"a": "orphan"})
		r.branch("tmp", orphan)
		// move main back and drop tmp so orphan is unreachable
		parent := r.repo.Storer
		_ = parent
		head, _ := r.repo.Head()
		commit, _ := r.repo.CommitObject(head.Hash())
		require.NoError(t, r.repo.Storer.SetReference(plumbing.NewHashReference("refs/heads/main", commit.ParentHashes[0])))
		r.dropBranch("tmp")

		_, err := fetchGit(t, r.src("a", orphan.String()))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not reachable")
	})
}

func TestFetchGitPathSafety(t *testing.T) {
	t.Run("unsafe paths rejected", func(t *testing.T) {
		for _, p := range []string{"../secret", "/etc/passwd", "a/../../b"} {
			_, err := NewGitSource("/tmp/repo", p, "main")
			require.Error(t, err, p)
			assert.Contains(t, err.Error(), "unsafe")
		}
	})

	t.Run("symlink escaping the repository rejected", func(t *testing.T) {
		r := newTestRepo(t)
		outside := filepath.Join(filepath.Dir(r.dir), filepath.Base(r.dir)+"-secret")
		require.NoError(t, os.WriteFile(outside, []byte("secret"), 0o600))
		t.Cleanup(func() { _ = os.Remove(outside) })
		require.NoError(t, os.Symlink(filepath.Join("..", filepath.Base(outside)), filepath.Join(r.dir, "link")))
		wt, _ := r.repo.Worktree()
		_, err := wt.Add("link")
		require.NoError(t, err)
		_, err = wt.Commit("l", &git.CommitOptions{Author: &object.Signature{Name: "T", Email: "t@e.com", When: time.Now()}})
		require.NoError(t, err)

		_, err = fetchGit(t, r.src("link", "main"))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "unsafe")
	})

	t.Run("symlink inside the repository allowed", func(t *testing.T) {
		r := newTestRepo(t)
		r.commit(map[string]string{"real.tmpl": "real"})
		require.NoError(t, os.Symlink("real.tmpl", filepath.Join(r.dir, "alias.tmpl")))
		wt, _ := r.repo.Worktree()
		_, _ = wt.Add("alias.tmpl")
		_, err := wt.Commit("l", &git.CommitOptions{Author: &object.Signature{Name: "T", Email: "t@e.com", When: time.Now()}})
		require.NoError(t, err)
		got, err := fetchGit(t, r.src("alias.tmpl", "main"))
		require.NoError(t, err)
		assert.Equal(t, "real", got)
	})

	t.Run("size limit", func(t *testing.T) {
		r := newTestRepo(t)
		r.commit(map[string]string{"big": "0123456789"})
		_, err := NewFetcher(Options{MaxBytes: 5}).Fetch(context.Background(), r.src("big", "main"), FetchOptions{})
		require.ErrorContains(t, err, "maximum size")
	})

	t.Run("directory", func(t *testing.T) {
		r := newTestRepo(t)
		r.commit(map[string]string{"d/x": "x"})
		_, err := fetchGit(t, r.src("d", "main"))
		require.Error(t, err)
	})
}

func TestGitAuth(t *testing.T) {
	assert.Nil(t, gitAuth("https://github.com/o/r", ""), "no token, no credentials")
	assert.Nil(t, gitAuth("ssh://git@github.com/o/r", "tok"), "ssh uses the agent")
	assert.Nil(t, gitAuth("git@github.com:o/r", "tok"))
	assert.Nil(t, gitAuth("/local/repo", "tok"))
	a := gitAuth("https://github.com/o/r", "tok")
	require.NotNil(t, a)
	assert.Contains(t, a.String(), "basic")
}

func TestGitCache(t *testing.T) {
	r := newTestRepo(t)
	c1 := r.commit(map[string]string{"a": "one"})
	clock := &fakeClock{t: time.Now()}
	dir := filepath.Join(t.TempDir(), "cache")
	f := NewFetcher(Options{CacheDir: dir, Now: clock.Now, LookupEnv: envOf(map[string]string{"CI": "1"})})
	ctx := context.Background()

	// hash-pinned: cached even in CI, and survives the repository going away
	pinned := r.src("a", c1.String())
	_, err := f.Fetch(ctx, pinned, FetchOptions{})
	require.NoError(t, err)
	require.NoError(t, os.RemoveAll(r.dir))
	clock.Advance(1000 * time.Hour)
	res, err := f.Fetch(ctx, pinned, FetchOptions{})
	require.NoError(t, err)
	assert.True(t, res.FromCache)
	assert.Equal(t, "one", string(res.Content))

	// branch-pinned in CI: not cached, so the vanished repository is an error
	_, err = f.Fetch(ctx, r.src("a", "main"), FetchOptions{})
	require.Error(t, err)
}
