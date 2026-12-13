package ecosystem

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/NatoNathan/shipyard/internal/config"
	"github.com/NatoNathan/shipyard/internal/fileutil"
	"github.com/NatoNathan/shipyard/pkg/semver"
)

var _ HandlerWithContext = (*DockerEcosystem)(nil)

// DockerEcosystem versions a container image. The version lives in the
// Dockerfile's ARG default and/or OCI version label when present; otherwise
// the image is tag-only and the version comes from git tags.
type DockerEcosystem struct {
	path string
	opts config.DockerOptions
	ctx  *HandlerContext
}

// NewDockerEcosystem creates a docker handler
func NewDockerEcosystem(path string, opts config.DockerOptions) *DockerEcosystem {
	return &DockerEcosystem{path: path, opts: opts}
}

// SetContext implements HandlerWithContext
func (d *DockerEcosystem) SetContext(ctx *HandlerContext) { d.ctx = ctx }

// ociVersionLabel matches org.opencontainers.image.version=VALUE, with the key
// and value optionally quoted, anywhere in a LABEL instruction.
var ociVersionLabel = regexp.MustCompile(`"?org\.opencontainers\.image\.version"?\s*=\s*"?(?P<version>[0-9][^"\s\\]*)`)

func argPattern(name string) *regexp.Regexp {
	return regexp.MustCompile(`(?mi)^\s*ARG\s+(?-i:` + regexp.QuoteMeta(name) + `)\s*=\s*"?(?P<version>[0-9][^"\s]*)`)
}

// dockerfileRel returns the Dockerfile path relative to the package
func (d *DockerEcosystem) dockerfileRel() string {
	if d.opts.Dockerfile != "" {
		return d.opts.Dockerfile
	}
	if _, err := os.Stat(filepath.Join(d.path, "Dockerfile")); err != nil {
		if _, err := os.Stat(filepath.Join(d.path, "Containerfile")); err == nil {
			return "Containerfile"
		}
	}
	return "Dockerfile"
}

// locations returns the regexes for the version locations this package uses
func (d *DockerEcosystem) locations() []*regexp.Regexp {
	var res []*regexp.Regexp
	if d.opts.VersionArg != "" {
		res = append(res, argPattern(d.opts.VersionArg))
	}
	if d.opts.OCILabel == nil || *d.opts.OCILabel {
		res = append(res, ociVersionLabel)
	}
	return res
}

// scan reads the Dockerfile and returns every version found, checking that
// explicitly configured locations exist.
func (d *DockerEcosystem) scan() (string, []byte, []string, error) {
	rel := d.dockerfileRel()
	full := filepath.Join(d.path, rel)
	content, err := fileutil.ReadFile(full)
	if err != nil {
		return "", nil, nil, fmt.Errorf("failed to read %s: %w", rel, err)
	}

	var versions []string
	if d.opts.VersionArg != "" {
		spans := findVersionSpans(content, argPattern(d.opts.VersionArg))
		if len(spans) == 0 {
			return "", nil, nil, fmt.Errorf("%s has no ARG %s=<version>", rel, d.opts.VersionArg)
		}
		for _, s := range spans {
			versions = append(versions, string(content[s[0]:s[1]]))
		}
	}
	if d.opts.OCILabel == nil || *d.opts.OCILabel {
		spans := findVersionSpans(content, ociVersionLabel)
		if len(spans) == 0 && d.opts.OCILabel != nil {
			return "", nil, nil, fmt.Errorf("%s has no org.opencontainers.image.version label", rel)
		}
		for _, s := range spans {
			versions = append(versions, string(content[s[0]:s[1]]))
		}
	}
	return full, content, versions, nil
}

// ReadVersion reads the version from the Dockerfile, or from git tags if the
// Dockerfile holds none.
func (d *DockerEcosystem) ReadVersion() (semver.Version, error) {
	_, _, versions, err := d.scan()
	if err != nil {
		return semver.Version{}, err
	}
	if len(versions) == 0 {
		return readTaggedVersion(d.ctx)
	}
	for _, v := range versions[1:] {
		if v != versions[0] {
			return semver.Version{}, fmt.Errorf("%s holds different versions: %q and %q", d.dockerfileRel(), versions[0], v)
		}
	}
	return semver.Parse(versions[0])
}

// UpdateVersion rewrites every ARG default and OCI label in the Dockerfile.
// A Dockerfile without version locations is left alone (tag-only image).
func (d *DockerEcosystem) UpdateVersion(v semver.Version) error {
	full, content, versions, err := d.scan()
	if err != nil {
		return err
	}
	if len(versions) == 0 {
		return nil
	}
	out := string(content)
	for _, re := range d.locations() {
		var b strings.Builder
		last := 0
		for _, s := range findVersionSpans([]byte(out), re) {
			b.WriteString(out[last:s[0]])
			b.WriteString(v.String())
			last = s[1]
		}
		b.WriteString(out[last:])
		out = b.String()
	}
	info, err := os.Stat(full)
	if err != nil {
		return err
	}
	return fileutil.WriteFile(full, []byte(out), info.Mode().Perm())
}

// GetVersionFiles returns the Dockerfile if it holds the version
func (d *DockerEcosystem) GetVersionFiles() []string {
	_, _, versions, err := d.scan()
	if err != nil || len(versions) == 0 {
		return nil
	}
	return []string{d.dockerfileRel()}
}

// DetectDockerImage reports whether dir has a Dockerfile or Containerfile
func DetectDockerImage(dir string) bool {
	for _, name := range []string{"Dockerfile", "Containerfile"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
			return true
		}
	}
	return false
}

var dockerTagRe = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}$`)

// ImageTags computes container image tags for a version.
// Prereleases only get their full version, so an -rc never moves "latest" or
// a floating major/minor tag. "+" (semver build metadata) is not allowed in
// image tags and becomes "-". If image is set, tags are returned as image:tag.
func ImageTags(v semver.Version, templates []string, image string) ([]string, error) {
	if len(templates) == 0 {
		templates = config.DefaultImageTags
	}
	if v.IsPreRelease() {
		templates = []string{"{{ .Version }}"}
	}

	seen := map[string]bool{}
	var tags []string
	for _, t := range templates {
		tag, err := renderVersionTemplate(t, v)
		if err != nil {
			return nil, fmt.Errorf("image tag template %q: %w", t, err)
		}
		tag = strings.ReplaceAll(tag, "+", "-")
		if !dockerTagRe.MatchString(tag) {
			return nil, fmt.Errorf("image tag %q (from %q) is not a valid tag: use [A-Za-z0-9_.-], max 128 chars, not starting with . or -", tag, t)
		}
		if seen[tag] {
			continue
		}
		seen[tag] = true
		if image != "" {
			tag = image + ":" + tag
		}
		tags = append(tags, tag)
	}
	return tags, nil
}
