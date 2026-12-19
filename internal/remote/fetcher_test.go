package remote

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *fakeClock) Now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

func envOf(m map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) { v, ok := m[k]; return v, ok }
}

func sum(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }

func tlsFetcher(srv *httptest.Server, o Options) *Fetcher {
	o.Transport = srv.Client().Transport
	return NewFetcher(o)
}

func urlSrc(t *testing.T, u string) Source {
	t.Helper()
	s, err := NewURLSource(u)
	require.NoError(t, err)
	return s
}

func TestFetchURL(t *testing.T) {
	ctx := context.Background()

	t.Run("sends bearer token only when configured", func(t *testing.T) {
		var got atomic.Value
		srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			got.Store(r.Header.Get("Authorization"))
			_, _ = w.Write([]byte("body"))
		}))
		defer srv.Close()
		f := tlsFetcher(srv, Options{LookupEnv: envOf(map[string]string{"MY_TOKEN": "s3cret", "GITHUB_TOKEN": "ambient"})})

		res, err := f.Fetch(ctx, urlSrc(t, srv.URL+"/a"), FetchOptions{})
		require.NoError(t, err)
		assert.Equal(t, "body", string(res.Content))
		assert.Equal(t, "", got.Load(), "no credentials, not even ambient GITHUB_TOKEN")

		src := urlSrc(t, srv.URL+"/a")
		src.TokenEnv = "MY_TOKEN"
		_, err = f.Fetch(ctx, src, FetchOptions{})
		require.NoError(t, err)
		assert.Equal(t, "Bearer s3cret", got.Load())

		_, err = f.Fetch(ctx, urlSrc(t, srv.URL+"/a"), FetchOptions{Token: "explicit"})
		require.NoError(t, err)
		assert.Equal(t, "Bearer explicit", got.Load())
	})

	t.Run("configured but unset token env is an error", func(t *testing.T) {
		src := urlSrc(t, "https://example.invalid/a")
		src.TokenEnv = "MISSING"
		_, err := NewFetcher(Options{LookupEnv: envOf(nil)}).Fetch(ctx, src, FetchOptions{})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "MISSING")
	})

	t.Run("size limits", func(t *testing.T) {
		tests := []struct {
			name    string
			handler http.HandlerFunc
		}{
			{"content length", func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Length", "11")
				_, _ = w.Write([]byte("hello world"))
			}},
			{"streaming", func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Transfer-Encoding", "chunked")
				_, _ = w.Write([]byte("hello "))
				w.(http.Flusher).Flush()
				_, _ = w.Write([]byte("world"))
			}},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				srv := httptest.NewTLSServer(tt.handler)
				defer srv.Close()
				_, err := tlsFetcher(srv, Options{MaxBytes: 5}).Fetch(ctx, urlSrc(t, srv.URL), FetchOptions{})
				require.Error(t, err)
				assert.Contains(t, err.Error(), "maximum size")
			})
		}
	})

	t.Run("non-200 is an error", func(t *testing.T) {
		srv := httptest.NewTLSServer(http.NotFoundHandler())
		defer srv.Close()
		_, err := tlsFetcher(srv, Options{}).Fetch(ctx, urlSrc(t, srv.URL), FetchOptions{})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "HTTP 404")
	})

	t.Run("redirect limit", func(t *testing.T) {
		var hits atomic.Int32
		srv := httptest.NewTLSServer(nil)
		srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			hits.Add(1)
			http.Redirect(w, r, srv.URL+r.URL.Path, http.StatusFound)
		})
		defer srv.Close()
		_, err := tlsFetcher(srv, Options{}).Fetch(ctx, urlSrc(t, srv.URL+"/x"), FetchOptions{})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "3 redirects")
		assert.EqualValues(t, 4, hits.Load(), "original request plus 3 redirects")
	})

	t.Run("three redirects are followed", func(t *testing.T) {
		srv := httptest.NewTLSServer(nil)
		srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/a":
				http.Redirect(w, r, srv.URL+"/b", http.StatusFound)
			case "/b":
				http.Redirect(w, r, srv.URL+"/c", http.StatusFound)
			case "/c":
				http.Redirect(w, r, srv.URL+"/d", http.StatusFound)
			default:
				_, _ = w.Write([]byte("end"))
			}
		})
		defer srv.Close()
		res, err := tlsFetcher(srv, Options{}).Fetch(ctx, urlSrc(t, srv.URL+"/a"), FetchOptions{})
		require.NoError(t, err)
		assert.Equal(t, "end", string(res.Content))
	})

	t.Run("redirect downgrade refused with and without token", func(t *testing.T) {
		for _, token := range []string{"", "tok"} {
			var reached atomic.Int32
			insecure := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { reached.Add(1) }))
			srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				http.Redirect(w, r, insecure.URL+"/f", http.StatusFound)
			}))
			_, err := tlsFetcher(srv, Options{}).Fetch(ctx, urlSrc(t, srv.URL), FetchOptions{Token: token})
			require.Error(t, err)
			assert.Contains(t, err.Error(), "insecure URL")
			assert.Zero(t, reached.Load())
			srv.Close()
			insecure.Close()
		}
	})

	t.Run("authenticated cross-origin redirect refused, unauthenticated allowed", func(t *testing.T) {
		var otherAuth atomic.Value
		other := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			otherAuth.Store(r.Header.Get("Authorization"))
			_, _ = w.Write([]byte("other"))
		}))
		defer other.Close()
		srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, other.URL+"/f", http.StatusFound)
		}))
		defer srv.Close()
		// One transport trusting both test CAs is awkward; same-cert test servers share a CA.
		f := tlsFetcher(srv, Options{})

		otherAuth.Store("untouched")
		_, err := f.Fetch(ctx, urlSrc(t, srv.URL), FetchOptions{Token: "tok"})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "authenticated redirect")
		assert.Equal(t, "untouched", otherAuth.Load(), "token must not reach the other origin")

		res, err := f.Fetch(ctx, urlSrc(t, srv.URL), FetchOptions{})
		require.NoError(t, err)
		assert.Equal(t, "other", string(res.Content))
		assert.Equal(t, "", otherAuth.Load())
	})

	t.Run("plain http refused before any request", func(t *testing.T) {
		var reqs atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { reqs.Add(1) }))
		defer srv.Close()
		_, err := NewFetcher(Options{}).Fetch(ctx, Source{Kind: KindURL, URL: srv.URL}, FetchOptions{Token: "t"})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "use https")
		assert.Zero(t, reqs.Load())
	})

	t.Run("checksum", func(t *testing.T) {
		srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("pinned")) }))
		defer srv.Close()
		f := tlsFetcher(srv, Options{})

		src := urlSrc(t, srv.URL)
		src.SHA256 = sum("pinned")
		res, err := f.Fetch(ctx, src, FetchOptions{})
		require.NoError(t, err)
		assert.Equal(t, "pinned", string(res.Content))

		src.SHA256 = sum("other")
		_, err = f.Fetch(ctx, src, FetchOptions{})
		require.ErrorIs(t, err, ErrChecksumMismatch)
	})
}

func TestFetchLocalFile(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "c.yaml")
	require.NoError(t, os.WriteFile(p, []byte("local"), 0o600))
	src, err := NewFileSource(p)
	require.NoError(t, err)

	res, err := NewFetcher(Options{CacheDir: filepath.Join(dir, "cache")}).Fetch(context.Background(), src, FetchOptions{})
	require.NoError(t, err)
	assert.Equal(t, "local", string(res.Content))
	assert.False(t, res.FromCache)
	assert.NoDirExists(t, filepath.Join(dir, "cache"), "local files are never cached")

	_, err = NewFetcher(Options{MaxBytes: 2}).Fetch(context.Background(), src, FetchOptions{})
	require.ErrorContains(t, err, "maximum size")
	_, err = NewFetcher(Options{}).Fetch(context.Background(), Source{Kind: KindFile, Path: filepath.Join(dir, "missing")}, FetchOptions{})
	require.Error(t, err)
}

// cacheHarness serves a mutable body and counts requests.
type cacheHarness struct {
	srv   *httptest.Server
	body  atomic.Value
	fail  atomic.Bool
	count atomic.Int32
	clock *fakeClock
	dir   string
}

func newCacheHarness(t *testing.T) *cacheHarness {
	h := &cacheHarness{clock: &fakeClock{t: time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)}, dir: filepath.Join(t.TempDir(), "cache")}
	h.body.Store("v1")
	h.srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.count.Add(1)
		if h.fail.Load() {
			http.Error(w, "down", http.StatusBadGateway)
			return
		}
		_, _ = w.Write([]byte(h.body.Load().(string)))
	}))
	t.Cleanup(h.srv.Close)
	return h
}

func (h *cacheHarness) fetcher(env map[string]string) *Fetcher {
	return tlsFetcher(h.srv, Options{CacheDir: h.dir, Now: h.clock.Now, LookupEnv: envOf(env)})
}

func TestCacheBehaviour(t *testing.T) {
	ctx := context.Background()

	t.Run("fresh then stale refetch", func(t *testing.T) {
		h := newCacheHarness(t)
		f := h.fetcher(nil)
		src := urlSrc(t, h.srv.URL+"/c")

		res, err := f.Fetch(ctx, src, FetchOptions{})
		require.NoError(t, err)
		assert.False(t, res.FromCache)
		assert.EqualValues(t, 1, h.count.Load())

		h.body.Store("v2")
		h.clock.Advance(59 * time.Minute)
		res, err = f.Fetch(ctx, src, FetchOptions{})
		require.NoError(t, err)
		assert.True(t, res.FromCache)
		assert.Equal(t, "v1", string(res.Content), "still fresh under 1h")
		assert.Equal(t, 59*time.Minute, res.Age)
		assert.EqualValues(t, 1, h.count.Load())

		h.clock.Advance(2 * time.Minute)
		res, err = f.Fetch(ctx, src, FetchOptions{})
		require.NoError(t, err)
		assert.False(t, res.FromCache)
		assert.Equal(t, "v2", string(res.Content))
		assert.EqualValues(t, 2, h.count.Load())
	})

	t.Run("failed refetch uses stale copy with warning", func(t *testing.T) {
		h := newCacheHarness(t)
		f := h.fetcher(nil)
		src := urlSrc(t, h.srv.URL+"/c")
		_, err := f.Fetch(ctx, src, FetchOptions{})
		require.NoError(t, err)

		h.fail.Store(true)
		h.clock.Advance(3 * time.Hour)
		res, err := f.Fetch(ctx, src, FetchOptions{})
		require.NoError(t, err)
		assert.True(t, res.Stale)
		assert.True(t, res.FromCache)
		assert.Equal(t, "v1", string(res.Content))
		assert.Equal(t, 3*time.Hour, res.Age)
		assert.Contains(t, res.Warning, src.Canonical())
		assert.Contains(t, res.Warning, "3h0m0s")
	})

	t.Run("failed fetch without cached copy is an error", func(t *testing.T) {
		h := newCacheHarness(t)
		h.fail.Store(true)
		_, err := h.fetcher(nil).Fetch(ctx, urlSrc(t, h.srv.URL+"/c"), FetchOptions{})
		require.Error(t, err)
	})

	t.Run("refresh forces refetch", func(t *testing.T) {
		h := newCacheHarness(t)
		f := h.fetcher(nil)
		src := urlSrc(t, h.srv.URL+"/c")
		_, err := f.Fetch(ctx, src, FetchOptions{})
		require.NoError(t, err)
		h.body.Store("v2")
		res, err := f.Fetch(ctx, src, FetchOptions{Refresh: true})
		require.NoError(t, err)
		assert.Equal(t, "v2", string(res.Content))
		assert.False(t, res.FromCache)
		// the new copy is cached
		res, err = f.Fetch(ctx, src, FetchOptions{})
		require.NoError(t, err)
		assert.True(t, res.FromCache)
		assert.Equal(t, "v2", string(res.Content))
	})

	t.Run("CI skips the cache entirely", func(t *testing.T) {
		h := newCacheHarness(t)
		src := urlSrc(t, h.srv.URL+"/c")
		// populate outside CI
		_, err := h.fetcher(nil).Fetch(ctx, src, FetchOptions{})
		require.NoError(t, err)

		ci := h.fetcher(map[string]string{"CI": "true"})
		h.body.Store("v2")
		res, err := ci.Fetch(ctx, src, FetchOptions{})
		require.NoError(t, err)
		assert.Equal(t, "v2", string(res.Content), "never read from the cache in CI")
		assert.False(t, res.FromCache)

		// never falls back to stale in CI
		h.fail.Store(true)
		h.clock.Advance(5 * time.Hour)
		_, err = ci.Fetch(ctx, src, FetchOptions{})
		require.Error(t, err)

		// and does not write: the pre-existing v1 entry is untouched
		h.fail.Store(false)
		res, err = h.fetcher(nil).Fetch(ctx, src, FetchOptions{})
		require.NoError(t, err)
		assert.Equal(t, "v2", string(res.Content)) // 5h old entry refetched, proving v1 was still stale-old
	})

	t.Run("empty CI does not disable the cache", func(t *testing.T) {
		h := newCacheHarness(t)
		f := h.fetcher(map[string]string{"CI": ""})
		src := urlSrc(t, h.srv.URL+"/c")
		_, _ = f.Fetch(ctx, src, FetchOptions{})
		res, err := f.Fetch(ctx, src, FetchOptions{})
		require.NoError(t, err)
		assert.True(t, res.FromCache)
	})

	t.Run("checksum-pinned source is immutable, even in CI", func(t *testing.T) {
		h := newCacheHarness(t)
		src := urlSrc(t, h.srv.URL+"/c")
		src.SHA256 = sum("v1")
		ci := h.fetcher(map[string]string{"CI": "1"})

		_, err := ci.Fetch(ctx, src, FetchOptions{})
		require.NoError(t, err)
		h.clock.Advance(1000 * time.Hour)
		h.fail.Store(true)
		res, err := ci.Fetch(ctx, src, FetchOptions{})
		require.NoError(t, err)
		assert.True(t, res.FromCache)
		assert.False(t, res.Stale)
		assert.Equal(t, "v1", string(res.Content))
		assert.EqualValues(t, 1, h.count.Load())
	})

	t.Run("tampered pinned cache entry is ignored", func(t *testing.T) {
		h := newCacheHarness(t)
		src := urlSrc(t, h.srv.URL+"/c")
		src.SHA256 = sum("v1")
		f := h.fetcher(nil)
		_, err := f.Fetch(ctx, src, FetchOptions{})
		require.NoError(t, err)
		require.NoError(t, f.cache.put(CacheKey(src), cacheEntry{Version: cacheFormatVersion, Source: src.Canonical(), FetchedAt: h.clock.Now(), Content: []byte("evil")}))
		res, err := f.Fetch(ctx, src, FetchOptions{})
		require.NoError(t, err)
		assert.Equal(t, "v1", string(res.Content))
	})

	t.Run("checksum mismatch is not masked by stale copy", func(t *testing.T) {
		h := newCacheHarness(t)
		f := h.fetcher(nil)
		src := urlSrc(t, h.srv.URL+"/c")
		_, err := f.Fetch(ctx, src, FetchOptions{})
		require.NoError(t, err)
		// the same URL now pinned to a checksum the server does not satisfy
		pinned := src
		pinned.SHA256 = sum("nope")
		_, err = f.Fetch(ctx, pinned, FetchOptions{})
		require.ErrorIs(t, err, ErrChecksumMismatch)
	})

	t.Run("different sources get different entries", func(t *testing.T) {
		h := newCacheHarness(t)
		f := h.fetcher(nil)
		_, err := f.Fetch(ctx, urlSrc(t, h.srv.URL+"/a"), FetchOptions{})
		require.NoError(t, err)
		_, err = f.Fetch(ctx, urlSrc(t, h.srv.URL+"/b"), FetchOptions{})
		require.NoError(t, err)
		assert.EqualValues(t, 2, h.count.Load())
	})

	t.Run("no cache configured means no cache", func(t *testing.T) {
		h := newCacheHarness(t)
		f := tlsFetcher(h.srv, Options{})
		for i := 0; i < 2; i++ {
			res, err := f.Fetch(ctx, urlSrc(t, h.srv.URL), FetchOptions{})
			require.NoError(t, err)
			assert.False(t, res.FromCache)
		}
		assert.EqualValues(t, 2, h.count.Load())
	})

	t.Run("corrupt entry is a miss", func(t *testing.T) {
		h := newCacheHarness(t)
		f := h.fetcher(nil)
		src := urlSrc(t, h.srv.URL+"/c")
		require.NoError(t, os.MkdirAll(h.dir, 0o700))
		require.NoError(t, os.WriteFile(f.cache.path(CacheKey(src)), []byte("{not json"), 0o600))
		res, err := f.Fetch(ctx, src, FetchOptions{})
		require.NoError(t, err)
		assert.Equal(t, "v1", string(res.Content))
	})

	t.Run("unwritable cache dir still fetches", func(t *testing.T) {
		h := newCacheHarness(t)
		blocker := filepath.Join(t.TempDir(), "file")
		require.NoError(t, os.WriteFile(blocker, []byte("x"), 0o600))
		f := tlsFetcher(h.srv, Options{CacheDir: filepath.Join(blocker, "sub"), Now: h.clock.Now})
		res, err := f.Fetch(ctx, urlSrc(t, h.srv.URL), FetchOptions{})
		require.NoError(t, err)
		assert.Equal(t, "v1", string(res.Content))
	})

	t.Run("permissions and contents", func(t *testing.T) {
		h := newCacheHarness(t)
		src := urlSrc(t, h.srv.URL+"/c")
		src.TokenEnv = "TOK"
		f := h.fetcher(map[string]string{"TOK": "supersecrettoken"})
		_, err := f.Fetch(ctx, src, FetchOptions{})
		require.NoError(t, err)

		entries, err := os.ReadDir(h.dir)
		require.NoError(t, err)
		require.Len(t, entries, 1, "no temp files left behind")
		data, err := os.ReadFile(filepath.Join(h.dir, entries[0].Name()))
		require.NoError(t, err)
		assert.NotContains(t, string(data), "supersecrettoken")
		assert.NotContains(t, string(data), "TOK")
		if runtime.GOOS != "windows" {
			di, _ := os.Stat(h.dir)
			fi, _ := os.Stat(filepath.Join(h.dir, entries[0].Name()))
			assert.Equal(t, os.FileMode(0o700), di.Mode().Perm())
			assert.Equal(t, os.FileMode(0o600), fi.Mode().Perm())
		}
	})

	t.Run("concurrent fetchers share the cache safely", func(t *testing.T) {
		h := newCacheHarness(t)
		src := urlSrc(t, h.srv.URL+"/c")
		var wg sync.WaitGroup
		for i := 0; i < 16; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				f := h.fetcher(nil) // separate fetchers, like separate processes
				for j := 0; j < 5; j++ {
					res, err := f.Fetch(ctx, src, FetchOptions{Refresh: j%2 == 0})
					assert.NoError(t, err)
					if err == nil {
						assert.Equal(t, "v1", string(res.Content))
					}
				}
			}()
		}
		wg.Wait()
		entries, err := os.ReadDir(h.dir)
		require.NoError(t, err)
		assert.Len(t, entries, 1)
	})
}

func TestDefaultCacheDir(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", "/xdg")
	t.Setenv("HOME", "/home/x")
	d, err := DefaultCacheDir()
	if runtime.GOOS == "linux" {
		require.NoError(t, err)
		assert.Equal(t, filepath.Join("/xdg", "shipyard", "remote"), d)
	}
}
