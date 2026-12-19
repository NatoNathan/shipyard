package remote

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const hash40 = "0123456789abcdef0123456789abcdef01234567"

func TestParseSource(t *testing.T) {
	tests := []struct {
		name      string
		in        string
		want      Source
		canonical string
		wantErr   string
	}{
		{"https url", "https://Example.com/a/b.tmpl", Source{Kind: KindURL, URL: "https://example.com/a/b.tmpl"}, "https://example.com/a/b.tmpl", ""},
		{"url fragment dropped", "https://example.com/a#frag", Source{Kind: KindURL, URL: "https://example.com/a"}, "https://example.com/a", ""},
		{"plain http refused", "http://example.com/a", Source{}, "", "use https"},
		{"http mixed case refused", "HTTP://example.com/a", Source{}, "", "use https"},
		{"url with credentials", "https://u:p@example.com/a", Source{}, "", "credentials"},
		{"git full", "git:https://github.com/org/repo.git#t/c.tmpl@v1.2.3",
			Source{Kind: KindGit, URL: "https://github.com/org/repo.git", Path: "t/c.tmpl", Ref: "v1.2.3"},
			"git:https://github.com/org/repo.git#t/c.tmpl@v1.2.3", ""},
		{"git default ref", "git:https://github.com/org/repo#c.tmpl",
			Source{Kind: KindGit, URL: "https://github.com/org/repo", Path: "c.tmpl", Ref: "main"},
			"git:https://github.com/org/repo#c.tmpl@main", ""},
		{"git shorthand", "git:github.com/org/repo#c.tmpl@dev",
			Source{Kind: KindGit, URL: "https://github.com/org/repo", Path: "c.tmpl", Ref: "dev"},
			"git:https://github.com/org/repo#c.tmpl@dev", ""},
		{"git hash lowercased", "git:github.com/org/repo#c.tmpl@" + strings.ToUpper(hash40),
			Source{Kind: KindGit, URL: "https://github.com/org/repo", Path: "c.tmpl", Ref: hash40},
			"git:https://github.com/org/repo#c.tmpl@" + hash40, ""},
		{"git refs ref", "git:https://h.io/r.git#c@refs/tags/v1",
			Source{Kind: KindGit, URL: "https://h.io/r.git", Path: "c", Ref: "refs/tags/v1"}, "git:https://h.io/r.git#c@refs/tags/v1", ""},
		{"git ssh url", "git:ssh://git@github.com/org/repo.git#c@main",
			Source{Kind: KindGit, URL: "ssh://git@github.com/org/repo.git", Path: "c", Ref: "main"}, "git:ssh://git@github.com/org/repo.git#c@main", ""},
		{"git scp url", "git:git@github.com:org/repo.git#c@main",
			Source{Kind: KindGit, URL: "git@github.com:org/repo.git", Path: "c", Ref: "main"}, "git:git@github.com:org/repo.git#c@main", ""},
		{"git local repo", "git:/srv/repo#c@main",
			Source{Kind: KindGit, URL: "/srv/repo", Path: "c", Ref: "main"}, "git:/srv/repo#c@main", ""},
		{"git http refused", "git:http://example.com/r.git#c@main", Source{}, "", "use https"},
		{"git http mixed case", "git:HTTP://example.com/r.git#c@main", Source{}, "", "use https"},
		{"git no path", "git:https://h.io/r.git", Source{}, "", "invalid git source"},
		{"git unsafe path", "git:/tmp/r#../secret@main", Source{}, "", "unsafe"},
		{"git absolute path", "git:/tmp/r#/etc/passwd@main", Source{}, "", "unsafe"},
		{"git password in url", "git:https://u:pw@h.io/r.git#c@main", Source{}, "", "passwords"},
		{"plain path", "templates/c.tmpl", Source{Kind: KindFile, Path: "templates/c.tmpl"}, "file:templates/c.tmpl", ""},
		{"file prefix", "file:./c.tmpl", Source{Kind: KindFile, Path: "./c.tmpl"}, "file:c.tmpl", ""},
		{"empty", "", Source{}, "", "empty"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseSource(tt.in)
			if tt.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.canonical, got.Canonical())
		})
	}
}

func TestSourceValidate(t *testing.T) {
	tests := []struct {
		name    string
		src     Source
		wantErr string
	}{
		{"bad sha length", Source{Kind: KindURL, URL: "https://h.io/a", SHA256: "abc"}, "64 hexadecimal"},
		{"sha on git", Source{Kind: KindGit, URL: "https://h.io/r", Path: "a", SHA256: strings.Repeat("a", 64)}, "only supported for url"},
		{"sha ok", Source{Kind: KindURL, URL: "https://h.io/a", SHA256: strings.Repeat("A", 64)}, ""},
		{"unknown kind", Source{}, "unknown"},
		{"non-https url", Source{Kind: KindURL, URL: "ftp://h.io/a"}, "only https"},
		{"git over http", Source{Kind: KindGit, URL: "http://h.io/r", Path: "a"}, "insecure URL"},
		{"git protocol", Source{Kind: KindGit, URL: "git://h.io/r", Path: "a"}, "insecure URL"},
		{"git protocol uppercase", Source{Kind: KindGit, URL: "GIT://h.io/r", Path: "a"}, "insecure URL"},
		{"git over ssh", Source{Kind: KindGit, URL: "ssh://git@h.io/r", Path: "a"}, ""},
		{"ref with space", Source{Kind: KindGit, URL: "https://h.io/r", Path: "a", Ref: "a b"}, "invalid git ref"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.src.Validate()
			if tt.wantErr == "" {
				require.NoError(t, err)
				return
			}
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.wantErr)
		})
	}
}

func TestSourceImmutable(t *testing.T) {
	assert.True(t, Source{Kind: KindGit, URL: "u", Path: "p", Ref: hash40}.Immutable())
	assert.True(t, Source{Kind: KindGit, URL: "u", Path: "p", Ref: strings.ToUpper(hash40)}.Immutable())
	assert.False(t, Source{Kind: KindGit, URL: "u", Path: "p", Ref: "v1.0.0"}.Immutable())
	assert.False(t, Source{Kind: KindGit, URL: "u", Path: "p", Ref: hash40[:39]}.Immutable())
	assert.True(t, Source{Kind: KindURL, URL: "https://h/a", SHA256: strings.Repeat("a", 64)}.Immutable())
	assert.False(t, Source{Kind: KindURL, URL: "https://h/a"}.Immutable())
	assert.False(t, Source{Kind: KindFile, Path: "a"}.Immutable())
}

func TestCanonicalExcludesToken(t *testing.T) {
	a := Source{Kind: KindURL, URL: "https://h.io/a", TokenEnv: "SECRET_ENV"}
	b := Source{Kind: KindURL, URL: "https://h.io/a"}
	assert.Equal(t, b.Canonical(), a.Canonical())
	assert.Equal(t, CacheKey(b), CacheKey(a))
	assert.NotContains(t, a.Canonical(), "SECRET_ENV")
	// a checksum pin changes the cache key but not the canonical identity
	c := Source{Kind: KindURL, URL: "https://h.io/a", SHA256: strings.Repeat("a", 64)}
	assert.Equal(t, b.Canonical(), c.Canonical())
	assert.NotEqual(t, CacheKey(b), CacheKey(c))
}

func TestSourceResolve(t *testing.T) {
	file := func(p string) Source { return Source{Kind: KindFile, Path: p} }
	tests := []struct {
		name    string
		base    Source
		rel     string
		want    string
		wantErr string
	}{
		{"url sibling", Source{Kind: KindURL, URL: "https://h.io/cfg/shipyard.yaml"}, "tmpl/c.tmpl", "https://h.io/cfg/tmpl/c.tmpl", ""},
		{"url parent", Source{Kind: KindURL, URL: "https://h.io/cfg/x/shipyard.yaml"}, "../c.tmpl", "https://h.io/cfg/c.tmpl", ""},
		{"url keeps query out of rel", Source{Kind: KindURL, URL: "https://h.io/cfg/s.yaml?x=1"}, "c.tmpl", "https://h.io/cfg/c.tmpl", ""},
		{"url absolute refused", Source{Kind: KindURL, URL: "https://h.io/cfg/s.yaml"}, "https://evil.io/x", "", "not a relative"},
		{"url scheme-relative refused", Source{Kind: KindURL, URL: "https://h.io/cfg/s.yaml"}, "//evil.io/x", "", "not a relative"},
		{"git sibling", Source{Kind: KindGit, URL: "https://h.io/r", Path: "cfg/shipyard.yaml", Ref: "v1"}, "t/c.tmpl", "git:https://h.io/r#cfg/t/c.tmpl@v1", ""},
		{"git parent", Source{Kind: KindGit, URL: "https://h.io/r", Path: "cfg/shipyard.yaml", Ref: hash40}, "../c.tmpl", "git:https://h.io/r#c.tmpl@" + hash40, ""},
		{"git escape", Source{Kind: KindGit, URL: "https://h.io/r", Path: "cfg/s.yaml", Ref: "v1"}, "../../c.tmpl", "", "escapes"},
		{"git absolute", Source{Kind: KindGit, URL: "https://h.io/r", Path: "cfg/s.yaml", Ref: "v1"}, "/etc/x", "", "not a relative"},
		{"file sibling", file("/etc/sy/shipyard.yaml"), "t.tmpl", "file:/etc/sy/t.tmpl", ""},
		{"file relative base", file("cfg/shipyard.yaml"), "../t.tmpl", "file:t.tmpl", ""},
		{"file absolute rel", file("cfg/s.yaml"), "/abs/t.tmpl", "file:/abs/t.tmpl", ""},
		{"empty", file("a"), "", "", "empty"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.base.Resolve(tt.rel)
			if tt.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, filepath.ToSlash(tt.want), filepath.ToSlash(got.Canonical()))
		})
	}

	t.Run("inherits token env, drops checksum", func(t *testing.T) {
		base := Source{Kind: KindURL, URL: "https://h.io/a/s.yaml", TokenEnv: "T", SHA256: strings.Repeat("a", 64)}
		got, err := base.Resolve("b.tmpl")
		require.NoError(t, err)
		assert.Equal(t, "T", got.TokenEnv)
		assert.Empty(t, got.SHA256)
	})
}
