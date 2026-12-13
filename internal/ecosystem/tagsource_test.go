package ecosystem

import (
	"testing"

	"github.com/NatoNathan/shipyard/pkg/semver"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTagPatternFromRendered(t *testing.T) {
	s := TagSentinelVersion.String()
	tests := []struct {
		name     string
		rendered string
		want     TagPattern
		wantErr  bool
	}{
		{"default", "v" + s, TagPattern{Prefix: "v"}, false},
		{"package prefix", "api/v" + s, TagPattern{Prefix: "api/v"}, false},
		{"suffix", "release-" + s + "-final", TagPattern{Prefix: "release-", Suffix: "-final"}, false},
		{"missing", "v1.0.0", TagPattern{}, true},
		{"twice", s + "/" + s, TagPattern{}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := TagPatternFromRendered(tt.rendered)
			if tt.wantErr {
				assert.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestTagPatternMatch(t *testing.T) {
	p := TagPattern{Prefix: "api/v"}
	tests := []struct {
		tag  string
		want string
		ok   bool
	}{
		{"api/v1.2.3", "1.2.3", true},
		{"api/v1.2.3-rc.1", "1.2.3-rc.1", true},
		{"api/v1.2.3+build.5", "1.2.3+build.5", true},
		{"web/v1.2.3", "", false},
		{"api/v1.2", "", false},
		{"api/vv1.2.3", "", false},
		{"api/v", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.tag, func(t *testing.T) {
			v, ok := p.Match(tt.tag)
			assert.Equal(t, tt.ok, ok)
			if ok {
				assert.Equal(t, tt.want, v.String())
			}
		})
	}

	// An empty prefix must not swallow v-prefixed tags of another scheme
	_, ok := TagPattern{}.Match("v1.2.3")
	assert.False(t, ok)
}

func TestLatestTaggedVersion(t *testing.T) {
	tags := []string{"v0.9.0", "vpc-v1.0.0", "vpc-v1.10.0", "vpc-v1.2.0", "vpc-v2.0.0-rc.1", "other-v9.0.0"}
	v, found := LatestTaggedVersion(tags, TagPattern{Prefix: "vpc-v"})
	require.True(t, found)
	assert.Equal(t, "2.0.0-rc.1", v.String())

	_, found = LatestTaggedVersion(tags, TagPattern{Prefix: "nope-v"})
	assert.False(t, found)
}

func TestReadTaggedVersionFallsBackToInitial(t *testing.T) {
	ctx := &HandlerContext{TagVersion: func() (semver.Version, bool, error) { return semver.Version{}, false, nil }}
	v, err := readTaggedVersion(ctx)
	require.NoError(t, err)
	assert.Equal(t, "0.0.0", v.String())

	_, err = readTaggedVersion(nil)
	assert.Error(t, err)
}
