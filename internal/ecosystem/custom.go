package ecosystem

import (
	"github.com/NatoNathan/shipyard/internal/config"
	"github.com/NatoNathan/shipyard/pkg/semver"
)

var _ HandlerWithContext = (*CustomEcosystem)(nil)

// CustomEcosystem versions files located by user-supplied regex patterns.
// With no files it falls back to git tags, making it a generic tag-only type.
type CustomEcosystem struct {
	path  string
	files []config.VersionFile
	ctx   *HandlerContext
}

// NewCustomEcosystem creates a custom handler
func NewCustomEcosystem(path string, opts *config.CustomOptions) *CustomEcosystem {
	c := &CustomEcosystem{path: path}
	if opts != nil {
		c.files = opts.Files
	}
	return c
}

// SetContext implements HandlerWithContext
func (c *CustomEcosystem) SetContext(ctx *HandlerContext) { c.ctx = ctx }

// ReadVersion reads the version from the readable files (which must agree),
// or from git tags when there are none.
func (c *CustomEcosystem) ReadVersion() (semver.Version, error) {
	v, found, err := readAgreedVersion(c.path, c.files)
	if err != nil {
		return semver.Version{}, err
	}
	if found {
		return v, nil
	}
	return readTaggedVersion(c.ctx)
}

// UpdateVersion rewrites every configured file
func (c *CustomEcosystem) UpdateVersion(v semver.Version) error {
	for _, vf := range c.files {
		if err := WriteVersionFile(c.path, vf, v); err != nil {
			return err
		}
	}
	return nil
}

// GetVersionFiles returns the configured files
func (c *CustomEcosystem) GetVersionFiles() []string { return uniquePaths(c.files) }
