package upgrade

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/NatoNathan/shipyard/pkg/semver"
)

const (
	// attestationRepo and attestationSignerWorkflow identify who may sign a
	// release archive: the release workflow of this repository.
	attestationRepo           = "NatoNathan/shipyard"
	attestationSignerWorkflow = "NatoNathan/shipyard/.github/workflows/release.yml"

	// firstAttestedRelease is the first release whose archives carry GitHub
	// build provenance attestations. Earlier releases have none, so there is
	// nothing to verify for them.
	firstAttestedRelease = "v0.7.4"
)

// ErrProvenanceUnavailable means provenance could not be checked because the
// tooling is missing or unusable, as opposed to the check running and failing.
// Callers warn and continue on this error; any other error is a failure.
var ErrProvenanceUnavailable = errors.New("provenance verification unavailable")

// ProvenanceVerifier checks the build provenance attestation of a release
// archive on disk.
type ProvenanceVerifier interface {
	// Verify returns nil when the archive has a valid attestation from the
	// release workflow, an error wrapping ErrProvenanceUnavailable when the
	// check could not be performed, and any other error when verification
	// ran and failed.
	Verify(ctx context.Context, archivePath string) error
}

// ghVerifier verifies attestations by shelling out to `gh attestation verify`.
// It is used instead of an in-process sigstore-go verifier, which would roughly
// double the module's dependency graph (TUF, protobuf specs, OpenTelemetry,
// gRPC, ...) for one rarely used command.
type ghVerifier struct {
	lookPath func(file string) (string, error)
	run      func(ctx context.Context, name string, args ...string) ([]byte, error)
}

func newGHVerifier() *ghVerifier {
	return &ghVerifier{lookPath: exec.LookPath, run: runCommand}
}

func runCommand(ctx context.Context, name string, args ...string) ([]byte, error) {
	// #nosec G204 -- name is the fixed `gh` binary and args are built from
	// constants plus a temp file path created by this process.
	cmd := exec.CommandContext(ctx, name, args...)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	return out.Bytes(), err
}

func (v *ghVerifier) Verify(ctx context.Context, archivePath string) error {
	ghPath, err := v.lookPath("gh")
	if err != nil {
		return fmt.Errorf("%w: the gh CLI is not installed (https://cli.github.com)", ErrProvenanceUnavailable)
	}

	// gh needs a token to read attestations from the GitHub API.
	if out, err := v.run(ctx, ghPath, "auth", "status"); err != nil {
		return fmt.Errorf("%w: gh is not authenticated (run `gh auth login` or set GH_TOKEN): %s",
			ErrProvenanceUnavailable, strings.TrimSpace(string(out)))
	}

	out, err := v.run(ctx, ghPath, "attestation", "verify", archivePath,
		"--repo", attestationRepo,
		"--signer-workflow", attestationSignerWorkflow,
	)
	if err != nil {
		return fmt.Errorf("gh attestation verify failed: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// requiresAttestation reports whether the release tag is expected to carry a
// build provenance attestation. A tag that cannot be parsed is treated as
// requiring one, so a malformed tag can never skip verification.
func requiresAttestation(tag string) bool {
	v, err := semver.Parse(strings.TrimPrefix(tag, "v"))
	if err != nil {
		return true
	}
	first, err := semver.Parse(strings.TrimPrefix(firstAttestedRelease, "v"))
	if err != nil {
		return true
	}
	return v.Compare(first) >= 0
}

// verifyProvenance checks the downloaded archive's build provenance after the
// checksum has been verified. Pre-attestation releases are skipped with a
// warning; a missing or unauthenticated gh CLI produces a warning; a failed
// verification returns an error.
func (u *ScriptUpgrader) verifyProvenance(ctx context.Context, tag, assetName string, archive []byte) error {
	if !requiresAttestation(tag) {
		u.log.Warn("%s predates build provenance attestations (first attested release: %s); provenance not verified",
			tag, firstAttestedRelease)
		return nil
	}

	verifier := u.verifier
	if verifier == nil {
		verifier = newGHVerifier()
	}

	dir, err := os.MkdirTemp("", "shipyard-provenance-*")
	if err != nil {
		return fmt.Errorf("failed to create temp dir for provenance check: %w", err)
	}
	defer func() { _ = os.RemoveAll(dir) }()

	archivePath := filepath.Join(dir, filepath.Base(assetName))
	if err := os.WriteFile(archivePath, archive, 0o600); err != nil {
		return fmt.Errorf("failed to write archive for provenance check: %w", err)
	}

	u.log.Info("Verifying build provenance...")
	if err := verifier.Verify(ctx, archivePath); err != nil {
		if errors.Is(err, ErrProvenanceUnavailable) {
			u.log.Warn("Build provenance was NOT verified (checksum only): %v", err)
			return nil
		}
		return err
	}
	u.log.Info("Build provenance verified")
	return nil
}
