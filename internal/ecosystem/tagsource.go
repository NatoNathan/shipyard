package ecosystem

import (
	"fmt"
	"strings"

	"github.com/NatoNathan/shipyard/pkg/semver"
)

// TagSentinelVersion is rendered through a package's tag template to find
// the fixed text around the version in its tag names.
var TagSentinelVersion = semver.Version{PreRelease: "shipyardsentinel"}

// TagPattern is the fixed text before and after the version in a package's tags,
// e.g. "api/v" and "" for the template "{{ .Package }}/v{{ .Version }}".
type TagPattern struct {
	Prefix string
	Suffix string
}

// String returns the pattern with a placeholder for the version
func (p TagPattern) String() string {
	return p.Prefix + "<version>" + p.Suffix
}

// TagPatternFromRendered derives a TagPattern from a tag name rendered with
// TagSentinelVersion. The sentinel must appear exactly once, otherwise the
// template transforms the version and tags can't be mapped back to versions.
func TagPatternFromRendered(tagName string) (TagPattern, error) {
	sentinel := TagSentinelVersion.String()
	if n := strings.Count(tagName, sentinel); n != 1 {
		return TagPattern{}, fmt.Errorf(
			"tag template must contain {{ .Version }} exactly once and unmodified to read versions from tags (rendered %q)",
			tagName)
	}
	i := strings.Index(tagName, sentinel)
	return TagPattern{Prefix: tagName[:i], Suffix: tagName[i+len(sentinel):]}, nil
}

// Match returns the version in tag if it fits the pattern. The middle part
// must be a semver that round-trips exactly, so "v1.2.3" does not match an
// empty prefix and "1.2" never matches.
func (p TagPattern) Match(tag string) (semver.Version, bool) {
	if !strings.HasPrefix(tag, p.Prefix) || !strings.HasSuffix(tag, p.Suffix) {
		return semver.Version{}, false
	}
	if len(tag) < len(p.Prefix)+len(p.Suffix) {
		return semver.Version{}, false
	}
	middle := tag[len(p.Prefix) : len(tag)-len(p.Suffix)]
	v, err := semver.Parse(middle)
	if err != nil || v.String() != middle {
		return semver.Version{}, false
	}
	return v, true
}

// LatestTaggedVersion returns the highest version among tags matching the pattern
func LatestTaggedVersion(tags []string, p TagPattern) (semver.Version, bool) {
	var best semver.Version
	found := false
	for _, tag := range tags {
		v, ok := p.Match(tag)
		if !ok {
			continue
		}
		if !found || v.Compare(best) > 0 {
			best, found = v, true
		}
	}
	return best, found
}

// readTaggedVersion reads the version from tags, falling back to the
// package's initialVersion when no tag matches.
func readTaggedVersion(ctx *HandlerContext) (semver.Version, error) {
	if ctx == nil || ctx.TagVersion == nil {
		return semver.Version{}, fmt.Errorf("this package reads its version from git tags, but no tag source is available")
	}
	v, found, err := ctx.TagVersion()
	if err != nil {
		return semver.Version{}, err
	}
	if found {
		return v, nil
	}
	if ctx.PackageConfig != nil {
		return ctx.PackageConfig.GetInitialVersion()
	}
	return semver.Version{}, nil
}
