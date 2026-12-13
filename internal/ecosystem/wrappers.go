package ecosystem

import (
	"fmt"

	"github.com/NatoNathan/shipyard/internal/config"
	"github.com/NatoNathan/shipyard/pkg/semver"
)

// TagOnly wraps a handler so the version comes from git tags and no files are
// written. If the wrapped handler can still read a version file, that file must
// agree with the latest tag, so drift fails loudly instead of being ignored.
func TagOnly(inner Handler, ctx *HandlerContext) Handler {
	return &tagOnlyHandler{inner: inner, ctx: ctx}
}

type tagOnlyHandler struct {
	inner Handler
	ctx   *HandlerContext
}

func (t *tagOnlyHandler) ReadVersion() (semver.Version, error) {
	if t.ctx == nil || t.ctx.TagVersion == nil {
		return readTaggedVersion(t.ctx)
	}
	tagged, found, err := t.ctx.TagVersion()
	if err != nil {
		return semver.Version{}, err
	}

	var fileVersion semver.Version
	fileErr := fmt.Errorf("no inner handler")
	if t.inner != nil {
		fileVersion, fileErr = t.inner.ReadVersion()
	}

	switch {
	case found && fileErr == nil && fileVersion.Compare(tagged) != 0:
		return semver.Version{}, fmt.Errorf(
			"tag-only package: latest tag says %s but the version file says %s; fix the file or the tag", tagged, fileVersion)
	case found:
		return tagged, nil
	case fileErr == nil:
		// No tags yet: adopt the file's version rather than restarting at 0.0.0
		return fileVersion, nil
	default:
		return readTaggedVersion(t.ctx)
	}
}

func (t *tagOnlyHandler) UpdateVersion(semver.Version) error { return nil }
func (t *tagOnlyHandler) GetVersionFiles() []string          { return nil }

// WithExtraFiles wraps a handler so extra files are rewritten after every
// update. Extra files are write-only: the wrapped handler stays the source of truth.
func WithExtraFiles(inner Handler, pkgPath string, files []config.VersionFile) Handler {
	if len(files) == 0 {
		return inner
	}
	return &extraFilesHandler{inner: inner, pkgPath: pkgPath, files: files}
}

type extraFilesHandler struct {
	inner   Handler
	pkgPath string
	files   []config.VersionFile
}

func (e *extraFilesHandler) ReadVersion() (semver.Version, error) { return e.inner.ReadVersion() }

func (e *extraFilesHandler) UpdateVersion(v semver.Version) error {
	if err := e.inner.UpdateVersion(v); err != nil {
		return err
	}
	for _, vf := range e.files {
		if err := WriteVersionFile(e.pkgPath, vf, v); err != nil {
			return fmt.Errorf("extraFiles: %w", err)
		}
	}
	return nil
}

func (e *extraFilesHandler) GetVersionFiles() []string {
	files := e.inner.GetVersionFiles()
	seen := map[string]bool{}
	for _, f := range files {
		seen[f] = true
	}
	for _, p := range uniquePaths(e.files) {
		if !seen[p] {
			files = append(files, p)
			seen[p] = true
		}
	}
	return files
}
