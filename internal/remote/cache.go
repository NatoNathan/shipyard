package remote

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

const cacheFormatVersion = 1

// DefaultCacheDir returns <os.UserCacheDir()>/shipyard/remote.
func DefaultCacheDir() (string, error) {
	base, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "shipyard", "remote"), nil
}

// CacheKey returns the cache key for a source: a hash of its canonical form
// and checksum pin. Tokens are never part of it.
func CacheKey(src Source) string {
	sum := sha256.Sum256([]byte(src.Canonical() + "\x00sha256=" + src.normalized().SHA256))
	return hex.EncodeToString(sum[:])
}

type cacheEntry struct {
	Version   int       `json:"version"`
	Source    string    `json:"source"`
	FetchedAt time.Time `json:"fetchedAt"`
	Content   []byte    `json:"content"`
}

type diskCache struct{ dir string }

func (c diskCache) path(key string) string { return filepath.Join(c.dir, key+".json") }

// get returns the entry for key, or ok=false on a miss or any problem
// (unreadable, corrupt, wrong source).
func (c diskCache) get(key string, src Source) (cacheEntry, bool) {
	data, err := os.ReadFile(c.path(key))
	if err != nil {
		return cacheEntry{}, false
	}
	var e cacheEntry
	if json.Unmarshal(data, &e) != nil || e.Version != cacheFormatVersion || e.Source != src.Canonical() {
		return cacheEntry{}, false
	}
	return e, true
}

// put writes the entry atomically (unique temp file in the same directory,
// then rename), so concurrent processes see either the old or the new entry,
// never a partial one. Errors are returned for the caller to ignore.
func (c diskCache) put(key string, e cacheEntry) error {
	if err := os.MkdirAll(c.dir, 0o700); err != nil {
		return err
	}
	data, err := json.Marshal(e)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(c.dir, ".tmp-*") // created 0600
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() { _ = os.Remove(tmpName) }
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		cleanup()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return err
	}
	if err := os.Rename(tmpName, c.path(key)); err != nil {
		cleanup()
		return err
	}
	return nil
}
