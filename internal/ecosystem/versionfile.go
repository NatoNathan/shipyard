package ecosystem

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/NatoNathan/shipyard/internal/config"
	"github.com/NatoNathan/shipyard/internal/fileutil"
	tmpl "github.com/NatoNathan/shipyard/internal/template"
	"github.com/NatoNathan/shipyard/pkg/semver"
)

// VersionTemplateContext is the data available to version-derived templates
// (image tags and VersionFile formats).
type VersionTemplateContext struct {
	Version    string
	Major      int
	Minor      int
	Patch      int
	Prerelease string
	Build      string
}

// NewVersionTemplateContext builds the template context for a version
func NewVersionTemplateContext(v semver.Version) VersionTemplateContext {
	return VersionTemplateContext{
		Version:    v.String(),
		Major:      v.Major,
		Minor:      v.Minor,
		Patch:      v.Patch,
		Prerelease: v.PreRelease,
		Build:      v.BuildMetadata,
	}
}

func renderVersionTemplate(text string, v semver.Version) (string, error) {
	out, err := tmpl.NewTemplateRenderer().Render(text, NewVersionTemplateContext(v))
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

// openVersionFile reads a version file, refusing symlinks so a pattern can't
// be redirected outside the repository.
func openVersionFile(pkgPath, rel string) (string, []byte, error) {
	full := filepath.Join(pkgPath, rel)
	info, err := os.Lstat(full)
	if err != nil {
		return "", nil, fmt.Errorf("failed to read %s: %w", rel, err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return "", nil, fmt.Errorf("%s is a symlink; version files must be regular files", rel)
	}
	content, err := fileutil.ReadFile(full)
	if err != nil {
		return "", nil, fmt.Errorf("failed to read %s: %w", rel, err)
	}
	return full, content, nil
}

// findVersionSpans returns the byte spans of the version text in content.
// With no pattern, the whole trimmed file is the single span.
func findVersionSpans(content []byte, re *regexp.Regexp) [][2]int {
	if re == nil {
		start := len(content) - len(strings.TrimLeft(string(content), " \t\r\n"))
		end := len(strings.TrimRight(string(content), " \t\r\n"))
		if end <= start {
			return nil
		}
		return [][2]int{{start, end}}
	}
	group := re.SubexpIndex(config.VersionGroup)
	var spans [][2]int
	for _, m := range re.FindAllSubmatchIndex(content, -1) {
		if m[2*group] < 0 {
			continue
		}
		spans = append(spans, [2]int{m[2*group], m[2*group+1]})
	}
	return spans
}

func describe(vf config.VersionFile) string {
	if vf.Pattern == "" {
		return vf.Path
	}
	return fmt.Sprintf("%s (pattern %q)", vf.Path, vf.Pattern)
}

// ReadVersionFile reads the version a VersionFile points at. Every match must
// hold the same version.
func ReadVersionFile(pkgPath string, vf config.VersionFile) (semver.Version, error) {
	if vf.Format != "" {
		return semver.Version{}, fmt.Errorf("%s has a format and is write-only", describe(vf))
	}
	re, err := vf.Compile()
	if err != nil {
		return semver.Version{}, err
	}
	_, content, err := openVersionFile(pkgPath, vf.Path)
	if err != nil {
		return semver.Version{}, err
	}
	spans := findVersionSpans(content, re)
	if len(spans) == 0 {
		return semver.Version{}, fmt.Errorf("no version found in %s", describe(vf))
	}
	first := string(content[spans[0][0]:spans[0][1]])
	for _, s := range spans[1:] {
		if other := string(content[s[0]:s[1]]); other != first {
			return semver.Version{}, fmt.Errorf("%s holds different versions: %q and %q", describe(vf), first, other)
		}
	}
	v, err := semver.Parse(first)
	if err != nil {
		return semver.Version{}, fmt.Errorf("%s: %w", describe(vf), err)
	}
	return v, nil
}

// WriteVersionFile replaces the version a VersionFile points at.
// replace "one" (default) needs exactly one match; "all" needs at least one.
func WriteVersionFile(pkgPath string, vf config.VersionFile, v semver.Version) error {
	re, err := vf.Compile()
	if err != nil {
		return err
	}
	full, content, err := openVersionFile(pkgPath, vf.Path)
	if err != nil {
		return err
	}

	value := v.String()
	if vf.Format != "" {
		value, err = renderVersionTemplate(vf.Format, v)
		if err != nil {
			return fmt.Errorf("%s: failed to render format: %w", describe(vf), err)
		}
	}

	spans := findVersionSpans(content, re)
	switch {
	case len(spans) == 0:
		return fmt.Errorf("no version found in %s", describe(vf))
	case len(spans) > 1 && vf.Replace != config.ReplaceAll:
		return fmt.Errorf("%s matched %d times; make the pattern more specific or set replace: all", describe(vf), len(spans))
	}

	var b strings.Builder
	last := 0
	for _, s := range spans {
		b.Write(content[last:s[0]])
		b.WriteString(value)
		last = s[1]
	}
	b.Write(content[last:])

	info, err := os.Stat(full)
	if err != nil {
		return err
	}
	return fileutil.WriteFile(full, []byte(b.String()), info.Mode().Perm())
}

// readAgreedVersion reads every readable file and fails if they disagree
func readAgreedVersion(pkgPath string, files []config.VersionFile) (semver.Version, bool, error) {
	var (
		result semver.Version
		from   string
		found  bool
	)
	for _, vf := range files {
		if vf.Format != "" {
			continue
		}
		v, err := ReadVersionFile(pkgPath, vf)
		if err != nil {
			return semver.Version{}, false, err
		}
		if found && v.String() != result.String() {
			return semver.Version{}, false, fmt.Errorf("version files disagree: %s has %s but %s has %s", from, result, describe(vf), v)
		}
		result, from, found = v, describe(vf), true
	}
	return result, found, nil
}

func uniquePaths(files []config.VersionFile) []string {
	seen := map[string]bool{}
	var out []string
	for _, vf := range files {
		p := filepath.Clean(vf.Path)
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	return out
}
