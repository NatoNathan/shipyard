package commands

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/NatoNathan/shipyard/internal/config"
	"github.com/NatoNathan/shipyard/internal/ecosystem"
	"github.com/NatoNathan/shipyard/pkg/semver"
)

// GetEcosystemHandler returns the appropriate ecosystem handler for a package
func GetEcosystemHandler(pkg config.Package, pkgPath string) (ecosystem.Handler, error) {
	return GetEcosystemHandlerWithContext(pkg, pkgPath, nil)
}

// GetEcosystemHandlerWithContext returns the appropriate ecosystem handler with optional context
func GetEcosystemHandlerWithContext(pkg config.Package, pkgPath string, ctx *ecosystem.HandlerContext) (ecosystem.Handler, error) {
	var handler ecosystem.Handler

	switch pkg.Ecosystem {
	case config.EcosystemGo:
		handler = ecosystem.NewGoEcosystem(pkgPath)
	case config.EcosystemNPM:
		handler = ecosystem.NewNPMEcosystem(pkgPath)
	case config.EcosystemPython:
		handler = ecosystem.NewPythonEcosystem(pkgPath)
	case config.EcosystemHelm:
		handler = ecosystem.NewHelmEcosystem(pkgPath)
	case config.EcosystemCargo:
		handler = ecosystem.NewCargoEcosystem(pkgPath)
	case config.EcosystemDeno:
		handler = ecosystem.NewDenoEcosystem(pkgPath)
	case config.EcosystemDocker:
		handler = ecosystem.NewDockerEcosystem(pkgPath, pkg.GetDockerOptions())
	case config.EcosystemTerraform, config.EcosystemOpenTofu:
		handler = ecosystem.NewTerraformEcosystem(pkgPath)
	case config.EcosystemCustom:
		handler = ecosystem.NewCustomEcosystem(pkgPath, pkg.Custom)
	default:
		return nil, fmt.Errorf("unsupported ecosystem: %s", pkg.Ecosystem)
	}

	// Set context if handler supports it and context is provided
	if ctx != nil {
		if hwc, ok := handler.(ecosystem.HandlerWithContext); ok {
			hwc.SetContext(ctx)
		}
	}

	// tag-only works for every ecosystem: version from git tags, no file writes
	if pkg.IsTagOnly() {
		handler = ecosystem.TagOnly(handler, ctx)
	}

	return ecosystem.WithExtraFiles(handler, pkgPath, pkg.ExtraFiles), nil
}

// ReadAllCurrentVersions reads current versions for all configured packages
func ReadAllCurrentVersions(projectPath string, cfg *config.Config) (map[string]semver.Version, error) {
	return readCurrentVersions(projectPath, cfg, cfg.Packages)
}

// readCurrentVersions reads current versions for the given packages of cfg.
// Packages that read from git tags are checked against all of cfg's packages.
func readCurrentVersions(projectPath string, cfg *config.Config, packages []config.Package) (map[string]semver.Version, error) {
	versions := make(map[string]semver.Version)
	tagSource := newTagVersionSource(projectPath, cfg)
	for _, pkg := range packages {
		pkgPath := filepath.Join(projectPath, pkg.Path)
		pkg := pkg
		handler, err := GetEcosystemHandlerWithContext(pkg, pkgPath, &ecosystem.HandlerContext{
			PackageConfig: &pkg,
			TagVersion:    tagSource(pkg),
		})
		if err != nil {
			return nil, err
		}
		ver, err := handler.ReadVersion()
		if err != nil {
			return nil, fmt.Errorf("failed to read version for %s: %w", pkg.Name, err)
		}
		versions[pkg.Name] = ver
	}
	return versions, nil
}

// CollectVersionFiles collects all version files that should be staged for the given packages
func CollectVersionFiles(projectPath string, cfg *config.Config, packageNames map[string]bool) ([]string, error) {
	var files []string
	for _, pkg := range cfg.Packages {
		if !packageNames[pkg.Name] {
			continue
		}
		pkgPath := filepath.Join(projectPath, pkg.Path)
		handler, err := GetEcosystemHandler(pkg, pkgPath)
		if err != nil {
			return nil, err
		}
		for _, vf := range handler.GetVersionFiles() {
			files = append(files, filepath.Join(pkgPath, vf))
		}
		// Add changelog if it exists
		changelogPath := filepath.Join(pkgPath, "CHANGELOG.md")
		if _, err := os.Stat(changelogPath); err == nil {
			files = append(files, changelogPath)
		}
	}
	return files, nil
}
