package fileutil

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
)

// LockPath returns where to keep the lock file guarding path.
//
// Locks live in the user's cache directory, keyed by the absolute path, so
// they never show up as untracked files in the repository (repos created
// before init wrote .shipyard/.gitignore had no ignore rule for them). If no
// cache directory is available, it falls back to a sibling "<path>.lock".
func LockPath(path string) string {
	fallback := path + ".lock"

	abs, err := filepath.Abs(path)
	if err != nil {
		return fallback
	}
	if resolved, err := filepath.EvalSymlinks(filepath.Dir(abs)); err == nil {
		abs = filepath.Join(resolved, filepath.Base(abs))
	}

	// The cache dir comes from the environment (XDG_CACHE_HOME, HOME). Only
	// accept a clean absolute path with no ".." elements.
	cache, err := os.UserCacheDir()
	if err != nil || !filepath.IsAbs(cache) || strings.Contains(cache, "..") {
		return fallback
	}
	dir := filepath.Join(cache, "shipyard", "locks")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fallback
	}

	sum := sha256.Sum256([]byte(abs))
	return filepath.Join(dir, hex.EncodeToString(sum[:16])+".lock")
}
