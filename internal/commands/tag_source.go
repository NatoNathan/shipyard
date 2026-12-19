package commands

import (
	"fmt"

	"github.com/NatoNathan/shipyard/internal/changelog"
	"github.com/NatoNathan/shipyard/internal/config"
	"github.com/NatoNathan/shipyard/internal/ecosystem"
	"github.com/NatoNathan/shipyard/internal/git"
	"github.com/NatoNathan/shipyard/internal/template"
	"github.com/NatoNathan/shipyard/pkg/semver"
)

// remoteTemplatesFor returns the template sources that came from remote
// configs (fetched through the cache with their config's auth), or nil.
func remoteTemplatesFor(cfg *config.Config) *template.RemoteTemplates {
	r := cfg.Resolution
	if r == nil || len(r.TemplateSources) == 0 {
		return nil
	}
	return &template.RemoteTemplates{Fetcher: r.Fetcher, Sources: r.TemplateSources, Refresh: r.Refresh, Warn: r.Warner.Warn}
}

// tagTemplateFor returns the tag template a package uses, as either a source
// (builtin:..., file, URL) or inline content. Mirrors the resolution in the
// version command.
func tagTemplateFor(cfg *config.Config, pkg config.Package) (source, inline string) {
	if pkg.Templates != nil && pkg.Templates.TagName != nil {
		if pkg.Templates.TagName.Inline != "" {
			return "", pkg.Templates.TagName.Inline
		}
		if pkg.Templates.TagName.Source != "" {
			return pkg.Templates.TagName.Source, ""
		}
	}
	if cfg.Templates.TagName != nil {
		if cfg.Templates.TagName.Inline != "" {
			return "", cfg.Templates.TagName.Inline
		}
		if cfg.Templates.TagName.Source != "" {
			return cfg.Templates.TagName.Source, ""
		}
	}
	return "builtin:default", ""
}

// tagPatternFor renders a package's tag template with the sentinel version
func tagPatternFor(projectPath string, cfg *config.Config, pkg config.Package) (ecosystem.TagPattern, error) {
	gen := changelog.NewChangelogGenerator()
	gen.SetBaseDir(projectPath)
	gen.SetRemoteTemplates(remoteTemplatesFor(cfg))

	source, inline := tagTemplateFor(cfg, pkg)
	var (
		name string
		err  error
	)
	if inline != "" {
		name, _, err = gen.GeneratePackageTagWithContext(nil, pkg.Name, ecosystem.TagSentinelVersion, inline)
	} else {
		name, _, err = gen.GeneratePackageTag(nil, pkg.Name, ecosystem.TagSentinelVersion, source)
	}
	if err != nil {
		return ecosystem.TagPattern{}, fmt.Errorf("failed to render tag template for %s: %w", pkg.Name, err)
	}
	return ecosystem.TagPatternFromRendered(name)
}

// newTagVersionSource returns a function that builds, per package, the lazy
// TagVersion lookup handlers use. Tags are listed once and shared.
//
// A package can only read its version from tags if no other package renders
// the same tag pattern; otherwise two packages would read each other's
// versions, so it fails instead of guessing.
func newTagVersionSource(projectPath string, cfg *config.Config) func(pkg config.Package) func() (semver.Version, bool, error) {
	var (
		tags    []string
		listErr error
		listed  bool
	)
	listTags := func() ([]string, error) {
		if !listed {
			tags, listErr = git.ListTagNames(projectPath)
			listed = true
		}
		return tags, listErr
	}

	return func(pkg config.Package) func() (semver.Version, bool, error) {
		return func() (semver.Version, bool, error) {
			pattern, err := tagPatternFor(projectPath, cfg, pkg)
			if err != nil {
				return semver.Version{}, false, err
			}
			for _, other := range cfg.Packages {
				if other.Name == pkg.Name {
					continue
				}
				otherPattern, err := tagPatternFor(projectPath, cfg, other)
				if err == nil && otherPattern == pattern {
					return semver.Version{}, false, fmt.Errorf(
						"packages %q and %q use the same tag pattern %s, so %q can't read its version from tags; "+
							"give it a per-package tagName such as \"{{ .Package }}/v{{ .Version }}\"",
						pkg.Name, other.Name, pattern, pkg.Name)
				}
			}

			all, err := listTags()
			if err != nil {
				return semver.Version{}, false, err
			}
			v, found := ecosystem.LatestTaggedVersion(all, pattern)
			return v, found, nil
		}
	}
}
