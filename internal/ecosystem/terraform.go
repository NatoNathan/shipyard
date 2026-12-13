package ecosystem

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/NatoNathan/shipyard/pkg/semver"
)

var _ HandlerWithContext = (*TerraformEcosystem)(nil)

// TerraformEcosystem handles Terraform/OpenTofu modules. Modules carry no
// version in their files; registries read it from git tags, so this handler
// is tag-only by design.
type TerraformEcosystem struct {
	path string
	ctx  *HandlerContext
}

// NewTerraformEcosystem creates a Terraform/OpenTofu module handler
func NewTerraformEcosystem(path string) *TerraformEcosystem {
	return &TerraformEcosystem{path: path}
}

// SetContext implements HandlerWithContext
func (t *TerraformEcosystem) SetContext(ctx *HandlerContext) { t.ctx = ctx }

// ReadVersion reads the module version from git tags
func (t *TerraformEcosystem) ReadVersion() (semver.Version, error) { return readTaggedVersion(t.ctx) }

// UpdateVersion is a no-op: the git tag is the version
func (t *TerraformEcosystem) UpdateVersion(semver.Version) error { return nil }

// GetVersionFiles returns nothing: modules have no version file
func (t *TerraformEcosystem) GetVersionFiles() []string { return nil }

var terraformBackendBlock = regexp.MustCompile(`(?m)^\s*backend\s+"[^"]*"\s*\{`)

// DetectTerraformModule reports whether dir looks like a reusable module
// (not a root configuration) and whether it uses OpenTofu-only .tofu files.
// Heuristic: .tf/.tofu files, a variables or outputs file, and no backend block.
func DetectTerraformModule(dir string) (isModule bool, tofu bool) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false, false
	}
	hasSource, hasInterface := false, false
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		ext := filepath.Ext(name)
		if ext != ".tf" && ext != ".tofu" {
			continue
		}
		hasSource = true
		if ext == ".tofu" {
			tofu = true
		}
		base := strings.TrimSuffix(name, ext)
		if base == "variables" || base == "outputs" {
			hasInterface = true
		}
		content, err := os.ReadFile(filepath.Join(dir, name)) // #nosec G304 -- walking the user's own repository
		if err == nil && terraformBackendBlock.Match(content) {
			return false, false
		}
	}
	return hasSource && hasInterface, tofu
}
