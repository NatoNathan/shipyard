package fileutil

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestLockPath(t *testing.T) {
	cache := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", cache) // os.UserCacheDir on Linux
	t.Setenv("HOME", cache)           // macOS fallback

	repo := t.TempDir()
	a := LockPath(filepath.Join(repo, ".shipyard", "history.json"))
	b := LockPath(filepath.Join(repo, ".shipyard", "prerelease.yml"))

	assert.NotEqual(t, a, b, "different files get different locks")
	assert.Equal(t, a, LockPath(filepath.Join(repo, ".shipyard", "history.json")), "stable for the same file")
	assert.False(t, strings.HasPrefix(a, repo), "lock must not live inside the repository")

	// Relative and absolute spellings of the same file share a lock
	wd, _ := os.Getwd()
	defer func() { _ = os.Chdir(wd) }()
	_ = os.Chdir(repo)
	assert.Equal(t, a, LockPath(filepath.Join(".shipyard", "history.json")))
}
