package remote

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/NatoNathan/shipyard/internal/fileutil"
)

// Defaults for a Fetcher.
const (
	DefaultTimeout      = 30 * time.Second
	DefaultMaxBytes     = int64(1 << 20)
	DefaultMaxRedirects = 3
	DefaultCacheTTL     = time.Hour
)

// ErrChecksumMismatch is returned (wrapped) when content does not match the
// source's expected sha256. It is never masked by a stale cache copy.
var ErrChecksumMismatch = errors.New("checksum mismatch")

// Options configure a Fetcher. The zero value is valid: defaults apply, no
// cache, real clock and environment.
type Options struct {
	Timeout      time.Duration // default 30s
	MaxBytes     int64         // default 1 MiB
	MaxRedirects int           // default 3

	// Transport overrides the HTTP transport (tests). nil uses the default.
	Transport http.RoundTripper

	// CacheDir enables the on-disk cache when non-empty. Use DefaultCacheDir
	// for the standard location. The cache is opt-in: leave empty for none.
	CacheDir string
	// CacheTTL is how long a mutable source's copy is fresh. Default 1h.
	CacheTTL time.Duration

	// Now is the clock. nil uses time.Now.
	Now func() time.Time
	// LookupEnv looks up environment variables (token and the CI flag).
	// nil uses os.LookupEnv.
	LookupEnv func(string) (string, bool)
}

// FetchOptions are per-call options.
type FetchOptions struct {
	// Refresh forces a refetch even when the cached copy is fresh. If the
	// refetch fails and a copy exists, the stale copy is still used (with a
	// warning), exactly as for an expired copy.
	Refresh bool
	// Token overrides the token that would be read from Source.TokenEnv.
	Token string
}

// Result is the outcome of a fetch.
type Result struct {
	Content []byte
	// Source is the source that was fetched.
	Source Source
	// FromCache is true when Content came from the on-disk cache.
	FromCache bool
	// Stale is true when a refetch failed and an expired cached copy was used.
	Stale bool
	// Age is the age of the cached copy (zero when freshly fetched).
	Age time.Duration
	// Warning is a ready-to-display message, set only when Stale is true. It
	// names the source and the copy's age. The fetcher never prints it.
	Warning string
}

// Fetcher fetches content from sources. It is safe for concurrent use.
type Fetcher struct {
	timeout      time.Duration
	maxBytes     int64
	maxRedirects int
	transport    http.RoundTripper
	cache        *diskCache
	ttl          time.Duration
	now          func() time.Time
	lookupEnv    func(string) (string, bool)
}

// NewFetcher creates a Fetcher.
func NewFetcher(o Options) *Fetcher {
	f := &Fetcher{
		timeout: o.Timeout, maxBytes: o.MaxBytes, maxRedirects: o.MaxRedirects,
		transport: o.Transport, ttl: o.CacheTTL, now: o.Now, lookupEnv: o.LookupEnv,
	}
	if f.timeout <= 0 {
		f.timeout = DefaultTimeout
	}
	if f.maxBytes <= 0 {
		f.maxBytes = DefaultMaxBytes
	}
	if f.maxRedirects <= 0 {
		f.maxRedirects = DefaultMaxRedirects
	}
	if f.ttl <= 0 {
		f.ttl = DefaultCacheTTL
	}
	if f.now == nil {
		f.now = time.Now
	}
	if f.lookupEnv == nil {
		f.lookupEnv = os.LookupEnv
	}
	if o.CacheDir != "" {
		f.cache = &diskCache{dir: o.CacheDir}
	}
	return f
}

// Fetch returns the content of src. Local files are read directly (never
// cached). Remote sources go through the cache when one is configured:
//
//   - immutable sources (commit-hash ref, sha256 pin): a cached copy is used
//     indefinitely, even when CI is set;
//   - otherwise, when the CI environment variable is non-empty the cache is
//     skipped entirely: always fetch, never fall back to a stale copy;
//   - otherwise a copy younger than the TTL is used as is; an older one is
//     refetched, and if that fails the stale copy is returned with Warning set.
//     With no copy a failed fetch is an error.
func (f *Fetcher) Fetch(ctx context.Context, src Source, opts FetchOptions) (*Result, error) {
	if err := src.Validate(); err != nil {
		return nil, err
	}
	src = src.normalized()

	if src.Kind == KindFile {
		content, err := f.readLocal(src.Path)
		if err != nil {
			return nil, err
		}
		return &Result{Content: content, Source: src}, nil
	}

	var (
		key    string
		cached cacheEntry
		have   bool
	)
	useCache := f.cache != nil
	immutable := src.Immutable()
	if useCache && !immutable {
		if v, ok := f.lookupEnv("CI"); ok && v != "" {
			useCache = false
		}
	}
	if useCache {
		key = CacheKey(src)
		cached, have = f.cache.get(key, src)
		if have && src.SHA256 != "" && !checksumMatches(cached.Content, src.SHA256) {
			have = false // corrupt or tampered entry
		}
		if have {
			age := f.now().Sub(cached.FetchedAt)
			if immutable || (!opts.Refresh && age >= 0 && age < f.ttl) {
				return &Result{Content: cached.Content, Source: src, FromCache: true, Age: max(age, 0)}, nil
			}
		}
	}

	content, err := f.fetchRemote(ctx, src, opts)
	if err != nil {
		if have && !errors.Is(err, ErrChecksumMismatch) {
			age := max(f.now().Sub(cached.FetchedAt), 0)
			return &Result{
				Content: cached.Content, Source: src, FromCache: true, Stale: true, Age: age,
				Warning: fmt.Sprintf("could not refresh %s (%v); using cached copy that is %s old",
					src.Canonical(), err, age.Round(time.Second)),
			}, nil
		}
		return nil, err
	}
	if useCache {
		// Best effort: an unwritable cache is just a cache miss next time.
		_ = f.cache.put(key, cacheEntry{Version: cacheFormatVersion, Source: src.Canonical(), FetchedAt: f.now(), Content: content})
	}
	return &Result{Content: content, Source: src}, nil
}

func (f *Fetcher) fetchRemote(ctx context.Context, src Source, opts FetchOptions) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, f.timeout)
	defer cancel()

	token := opts.Token
	if token == "" && src.TokenEnv != "" {
		if v, ok := f.lookupEnv(src.TokenEnv); ok {
			token = v
		}
		if token == "" {
			return nil, fmt.Errorf("auth token environment variable %s is not set", src.TokenEnv)
		}
	}

	var (
		content []byte
		err     error
	)
	switch src.Kind {
	case KindURL:
		content, err = f.fetchURL(ctx, src, token)
	case KindGit:
		content, err = f.fetchGit(ctx, src, token)
	}
	if err != nil {
		return nil, err
	}
	if src.SHA256 != "" && !checksumMatches(content, src.SHA256) {
		return nil, fmt.Errorf("%w: %s does not match expected sha256 %s", ErrChecksumMismatch, src.Canonical(), src.SHA256)
	}
	return content, nil
}

func (f *Fetcher) readLocal(p string) ([]byte, error) {
	info, err := os.Stat(p)
	if err != nil {
		return nil, fmt.Errorf("failed to read %s: %w", p, err)
	}
	if info.Size() > f.maxBytes {
		return nil, fmt.Errorf("content exceeds maximum size of %d bytes", f.maxBytes)
	}
	content, err := fileutil.ReadFile(p)
	if err != nil {
		return nil, fmt.Errorf("failed to read %s: %w", p, err)
	}
	return content, nil
}

func checksumMatches(content []byte, want string) bool {
	sum := sha256.Sum256(content)
	return strings.EqualFold(hex.EncodeToString(sum[:]), want)
}
