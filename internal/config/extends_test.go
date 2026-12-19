package config

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseRemoteConfig(t *testing.T) {
	cases := []struct {
		in   string
		want RemoteConfig
	}{
		{"https://example.com/a.yaml", RemoteConfig{URL: "https://example.com/a.yaml"}},
		{"https://raw.githubusercontent.com/o/r/main/a.yaml", RemoteConfig{URL: "https://raw.githubusercontent.com/o/r/main/a.yaml"}},
		{"https://github.com/o/r.git", RemoteConfig{Git: "https://github.com/o/r.git", Path: DefaultRemoteConfigPath, Ref: "main"}},
		{"https://github.com/o/r#cfg.yaml", RemoteConfig{Git: "https://github.com/o/r", Path: "cfg.yaml", Ref: "main"}},
		{"git@github.com:o/r.git#x/y.yaml@v1", RemoteConfig{Git: "git@github.com:o/r.git", Path: "x/y.yaml", Ref: "v1"}},
		{"git:github.com/o/r#a.yaml@abc", RemoteConfig{Git: "github.com/o/r", Path: "a.yaml", Ref: "abc"}},
		{"ssh://git@host/o/r.git", RemoteConfig{Git: "ssh://git@host/o/r.git", Path: DefaultRemoteConfigPath, Ref: "main"}},
		{"./a.yaml", RemoteConfig{File: "./a.yaml"}},
		{"../a.yaml", RemoteConfig{File: "../a.yaml"}},
		{"/etc/a.yaml", RemoteConfig{File: "/etc/a.yaml"}},
		{"file:/etc/a.yaml", RemoteConfig{File: "/etc/a.yaml"}},
		{"file:///etc/a.yaml", RemoteConfig{File: "/etc/a.yaml"}},
	}
	for _, tc := range cases {
		t.Run(tc.in, func(t *testing.T) {
			got, err := ParseRemoteConfig(tc.in)
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
	_, err := ParseRemoteConfig("  ")
	assert.Error(t, err)
}

func TestRemoteConfig_Source(t *testing.T) {
	sha := strings.Repeat("ab", 32)
	cases := []struct {
		name    string
		rc      RemoteConfig
		want    string // canonical
		wantErr string
	}{
		{"url", RemoteConfig{URL: "https://example.com/a.yaml"}, "https://example.com/a.yaml", ""},
		{"url with checksum", RemoteConfig{URL: "https://example.com/a.yaml", Checksum: "sha256:" + sha}, "https://example.com/a.yaml", ""},
		{"git defaults", RemoteConfig{Git: "github.com/o/r"}, "git:https://github.com/o/r#.shipyard/shipyard.yaml@main", ""},
		{"git explicit", RemoteConfig{Git: "https://github.com/o/r", Path: "c.yaml", Ref: "v1"}, "git:https://github.com/o/r#c.yaml@v1", ""},
		{"file relative", RemoteConfig{File: "x/a.yaml"}, "file:/base/x/a.yaml", ""},
		{"file absolute", RemoteConfig{File: "/etc/a.yaml"}, "file:/etc/a.yaml", ""},
		{"none", RemoteConfig{}, "", "exactly one"},
		{"two", RemoteConfig{URL: "https://e.com/a", Git: "x/y"}, "", "exactly one"},
		{"http refused", RemoteConfig{URL: "http://example.com/a.yaml"}, "", "https"},
		{"checksum on git", RemoteConfig{Git: "github.com/o/r", Checksum: "sha256:" + sha}, "", "only supported for url"},
		{"checksum on file", RemoteConfig{File: "a", Checksum: "sha256:" + sha}, "", "only supported for url"},
		{"checksum other algorithm", RemoteConfig{URL: "https://e.com/a", Checksum: "sha512:" + sha}, "", "only sha256:"},
		{"checksum no prefix", RemoteConfig{URL: "https://e.com/a", Checksum: sha}, "", "only sha256:"},
		{"checksum short", RemoteConfig{URL: "https://e.com/a", Checksum: "sha256:ab"}, "", "64 hex"},
		{"auth not a variable name", RemoteConfig{URL: "https://e.com/a", Auth: "ghp_x.y z"}, "", "NAME of an environment variable"},
		{"auth on file", RemoteConfig{File: "a", Auth: "TOK"}, "", "not applicable"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			src, err := tc.rc.Source("/base")
			if tc.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.wantErr)
				assert.NotContains(t, err.Error(), "ghp_x")
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, src.Canonical())
		})
	}

	t.Run("auth and checksum map to the source", func(t *testing.T) {
		src, err := RemoteConfig{URL: "https://example.com/a.yaml", Auth: "TOK", Checksum: "sha256:" + strings.ToUpper(sha)}.Source("")
		require.NoError(t, err)
		assert.Equal(t, "TOK", src.TokenEnv)
		assert.Equal(t, strings.ToUpper(sha), src.SHA256)
		assert.True(t, src.Immutable())
	})
}
