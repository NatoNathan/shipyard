package config

import (
	"fmt"
	"path/filepath"
	"regexp"

	"github.com/NatoNathan/shipyard/pkg/semver"
)

// VersionGroup is the named regex group that must capture the version in a VersionFile pattern
const VersionGroup = "version"

// Replace modes for VersionFile
const (
	ReplaceOne = "one" // exactly one match required (default)
	ReplaceAll = "all" // one or more matches, all replaced
)

// VersionFile locates a version string inside a file with a regular expression.
type VersionFile struct {
	// Path is relative to the package path and must stay inside the repository
	Path string `yaml:"path"`
	// Pattern is a Go (RE2) regular expression with a named group "version".
	// Empty means the whole file (trimmed) is the version.
	Pattern string `yaml:"pattern,omitempty"`
	// Format is a template rendered with the new version to produce the replacement
	// (e.g. Android versionCode). Files with a format are write-only.
	Format string `yaml:"format,omitempty"`
	// Replace is "one" (default, exactly one match) or "all"
	Replace string `yaml:"replace,omitempty"`
}

// DockerOptions configures the docker ecosystem
type DockerOptions struct {
	// Dockerfile path relative to the package path (default "Dockerfile", falls back to "Containerfile")
	Dockerfile string `yaml:"dockerfile,omitempty"`
	// VersionArg names a build ARG whose default holds the version (ARG VERSION=1.2.3). Empty = don't touch ARGs.
	VersionArg string `yaml:"versionArg,omitempty" mapstructure:"versionArg"`
	// OCILabel controls the org.opencontainers.image.version label:
	// nil = update it if present, true = required, false = never touch it
	OCILabel *bool `yaml:"ociLabel,omitempty" mapstructure:"ociLabel"`
	// ImageTags are templates for image tags derived from a stable version
	ImageTags []string `yaml:"imageTags,omitempty" mapstructure:"imageTags"`
}

// CustomOptions configures the custom ecosystem
type CustomOptions struct {
	// Files that hold the version. Empty = version comes from git tags.
	Files []VersionFile `yaml:"files,omitempty"`
}

// DefaultImageTags are used when a docker package does not set imageTags
var DefaultImageTags = []string{
	"{{ .Version }}",
	"{{ .Major }}.{{ .Minor }}",
	"{{ .Major }}",
	"latest",
}

// IsTerraform reports whether an ecosystem name is terraform or its opentofu alias
func IsTerraform(ecosystem string) bool {
	return ecosystem == EcosystemTerraform || ecosystem == EcosystemOpenTofu
}

// GetDockerOptions returns the docker options, never nil
func (p *Package) GetDockerOptions() DockerOptions {
	if p.Docker == nil {
		return DockerOptions{}
	}
	return *p.Docker
}

// GetInitialVersion returns the configured initial version or 0.0.0
func (p *Package) GetInitialVersion() (semver.Version, error) {
	if p.InitialVersion == "" {
		return semver.Version{}, nil
	}
	return semver.Parse(p.InitialVersion)
}

// validateEcosystemSettings checks ecosystem-specific blocks for a package
func (p *Package) validateEcosystemSettings() error {
	if p.Docker != nil && p.Ecosystem != EcosystemDocker {
		return fmt.Errorf("docker settings are only valid for ecosystem %q", EcosystemDocker)
	}
	if p.Custom != nil && p.Ecosystem != EcosystemCustom {
		return fmt.Errorf("custom settings are only valid for ecosystem %q", EcosystemCustom)
	}

	if p.InitialVersion != "" {
		if _, err := semver.Parse(p.InitialVersion); err != nil {
			return fmt.Errorf("invalid initialVersion: %w", err)
		}
	}

	for i, vf := range p.ExtraFiles {
		if err := vf.Validate(p.Path); err != nil {
			return fmt.Errorf("extraFiles[%d]: %w", i, err)
		}
	}

	if p.Custom != nil {
		for i, vf := range p.Custom.Files {
			if err := vf.Validate(p.Path); err != nil {
				return fmt.Errorf("custom.files[%d]: %w", i, err)
			}
		}
	}

	if p.Docker != nil {
		if p.Docker.Dockerfile != "" && !filepath.IsLocal(filepath.Join(p.Path, p.Docker.Dockerfile)) {
			return fmt.Errorf("docker.dockerfile %q must stay inside the repository", p.Docker.Dockerfile)
		}
		if p.Docker.VersionArg != "" && !dockerArgName.MatchString(p.Docker.VersionArg) {
			return fmt.Errorf("docker.versionArg %q is not a valid ARG name", p.Docker.VersionArg)
		}
	}

	return nil
}

var dockerArgName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// Validate checks a VersionFile. pkgPath is the package path relative to the repo root.
func (vf VersionFile) Validate(pkgPath string) error {
	if vf.Path == "" {
		return fmt.Errorf("path is required")
	}
	if filepath.IsAbs(vf.Path) || !filepath.IsLocal(filepath.Join(pkgPath, vf.Path)) {
		return fmt.Errorf("path %q must be relative and stay inside the repository", vf.Path)
	}
	switch vf.Replace {
	case "", ReplaceOne, ReplaceAll:
	default:
		return fmt.Errorf("replace must be %q or %q, got %q", ReplaceOne, ReplaceAll, vf.Replace)
	}
	if vf.Pattern == "" {
		return nil
	}
	_, err := vf.Compile()
	return err
}

// Compile compiles the pattern and checks it has a "version" group.
// A nil regexp with nil error means the whole file is the version.
func (vf VersionFile) Compile() (*regexp.Regexp, error) {
	if vf.Pattern == "" {
		return nil, nil
	}
	re, err := regexp.Compile(vf.Pattern)
	if err != nil {
		return nil, fmt.Errorf("invalid pattern %q: %w", vf.Pattern, err)
	}
	if re.SubexpIndex(VersionGroup) < 0 {
		return nil, fmt.Errorf("pattern %q has no named group (?P<%s>...)", vf.Pattern, VersionGroup)
	}
	return re, nil
}
