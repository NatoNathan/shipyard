// Shipyard Dagger Module
//
// This module handles building, packaging, and releasing the Shipyard CLI tool
// across multiple platforms and distribution channels.

package main

import (
	"context"
	"dagger/shipyard/internal/dagger"
	"fmt"
	"regexp"
	"strings"
	"sync"
)

// releaseVersionPattern is the shape of a release tag. The version ends up in
// shell commands, the npm install script and the Homebrew formula, so anything
// else (Git allows `$`, `;`, quotes and backticks in tag names) is rejected.
var releaseVersionPattern = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?(\+[0-9A-Za-z.-]+)?$`)

func validateReleaseVersion(version string) error {
	if !releaseVersionPattern.MatchString(version) {
		return fmt.Errorf("invalid release version %q: expected vMAJOR.MINOR.PATCH", version)
	}
	return nil
}

type Shipyard struct{}

// Dist builds and packages a release without publishing it. The result has
// two subdirectories: packages/ (archives and checksums.txt, uploaded to the
// GitHub release) and binaries/ (raw per-platform builds, used for Docker).
// Pass it back to release via --dist to publish exactly these files.
func (m *Shipyard) Dist(
	ctx context.Context,
	// Source code directory
	source *dagger.Directory,
	// Version string (e.g., "v1.2.3")
	version string,
) (*dagger.Directory, error) {
	if err := validateReleaseVersion(version); err != nil {
		return nil, err
	}
	commit, err := gitCommit(ctx, source)
	if err != nil {
		return nil, err
	}

	buildArtifacts, packageArtifacts, err := m.buildAndPackage(ctx, source, version, commit)
	if err != nil {
		return nil, err
	}

	return dag.Directory().
		WithDirectory("packages", packageArtifacts).
		WithDirectory("binaries", buildArtifacts), nil
}

func (m *Shipyard) buildAndPackage(ctx context.Context, source *dagger.Directory, version, commit string) (*dagger.Directory, *dagger.Directory, error) {
	fmt.Printf("\n📦 Stage 1: Building binaries...\n")
	buildArtifacts := m.Build(ctx, source, version, commit)

	fmt.Printf("\n📦 Stage 2: Creating distribution packages...\n")
	packageArtifacts, err := m.Package(ctx, buildArtifacts, version)
	if err != nil {
		return nil, nil, fmt.Errorf("packaging failed: %w", err)
	}

	return buildArtifacts, packageArtifacts, nil
}

func gitCommit(ctx context.Context, source *dagger.Directory) (string, error) {
	commit, err := dag.Container().
		From(GitImage).
		WithMountedDirectory("/src", source).
		WithWorkdir("/src").
		WithExec([]string{"git", "rev-parse", "HEAD"}).
		Stdout(ctx)
	if err != nil {
		return "", fmt.Errorf("failed to get git commit: %w", err)
	}
	return strings.TrimSpace(commit), nil
}

// Release builds, packages, and publishes Shipyard to all distribution channels
func (m *Shipyard) Release(
	ctx context.Context,
	// Source code directory
	source *dagger.Directory,
	// Version string (e.g., "v1.2.3")
	version string,
	// GitHub token for releases and Docker registry
	githubToken *dagger.Secret,
	// GitHub Actions OIDC token request URL for npm trusted publishing (ACTIONS_ID_TOKEN_REQUEST_URL)
	npmOidcTokenUrl string,
	// GitHub Actions OIDC bearer token for npm trusted publishing (ACTIONS_ID_TOKEN_REQUEST_TOKEN)
	npmOidcToken *dagger.Secret,
	// Docker registry (e.g., "ghcr.io/natonathan/shipyard")
	// +default="ghcr.io/natonathan/shipyard"
	dockerRegistry string,
	// Docker registry username (GitHub actor for GHCR)
	dockerUsername string,
	// Docker registry token (usually same as GitHub token for ghcr.io)
	// +optional
	dockerToken *dagger.Secret,
	// Pre-built output of the dist function (packages/ and binaries/). When
	// set, these exact files are published instead of rebuilding, so that
	// attestations generated for them match what users download.
	// +optional
	dist *dagger.Directory,
	// File of KEY=VALUE lines with the GitHub Actions run context, used by
	// npm to build its provenance statement.
	// +optional
	githubEnv *dagger.File,
) error {
	// Use GitHub token for Docker if not provided
	if dockerToken == nil {
		dockerToken = githubToken
	}
	if err := validateReleaseVersion(version); err != nil {
		return err
	}
	if npmOidcTokenUrl == "" {
		return fmt.Errorf("npm OIDC token request URL is required")
	}
	if npmOidcToken == nil {
		return fmt.Errorf("npm OIDC token request token is required")
	}

	commit, err := gitCommit(ctx, source)
	if err != nil {
		return err
	}

	var buildArtifacts, packageArtifacts *dagger.Directory
	if dist != nil {
		fmt.Printf("🚢 Publishing pre-built Shipyard %s (commit: %.7s)\n", version, commit)
		buildArtifacts = dist.Directory("binaries")
		packageArtifacts = dist.Directory("packages")
	} else {
		fmt.Printf("🚢 Building Shipyard %s (commit: %.7s)\n", version, commit)
		buildArtifacts, packageArtifacts, err = m.buildAndPackage(ctx, source, version, commit)
		if err != nil {
			return err
		}
	}

	// Stage 3: Publish (all in parallel)
	fmt.Printf("\n🚀 Stage 3: Publishing to distribution channels...\n")

	var wg sync.WaitGroup
	errors := make(chan error, 4)

	// Publish to GitHub
	wg.Add(1)
	go func() {
		defer wg.Done()
		if err := m.PublishGitHub(ctx, source, packageArtifacts, version, commit, githubToken); err != nil {
			errors <- fmt.Errorf("GitHub: %w", err)
		}
	}()

	// Publish to Homebrew
	wg.Add(1)
	go func() {
		defer wg.Done()
		if err := m.PublishHomebrew(ctx, packageArtifacts, version, githubToken); err != nil {
			errors <- fmt.Errorf("Homebrew: %w", err)
		}
	}()

	// Publish to npm
	wg.Add(1)
	go func() {
		defer wg.Done()
		if err := m.PublishNPM(ctx, packageArtifacts, version, npmOidcTokenUrl, npmOidcToken, githubEnv); err != nil {
			errors <- fmt.Errorf("npm: %w", err)
		}
	}()

	// Publish to Docker
	wg.Add(1)
	go func() {
		defer wg.Done()
		if err := m.PublishDocker(ctx, buildArtifacts, version, dockerRegistry, dockerUsername, dockerToken); err != nil {
			errors <- fmt.Errorf("Docker: %w", err)
		}
	}()

	// Wait for all publishers
	wg.Wait()
	close(errors)

	// Collect errors
	var publishErrors []error
	for err := range errors {
		publishErrors = append(publishErrors, err)
	}

	if len(publishErrors) > 0 {
		fmt.Printf("\n❌ Release failed with %d error(s):\n", len(publishErrors))
		for _, err := range publishErrors {
			fmt.Printf("  - %v\n", err)
		}
		return fmt.Errorf("release failed")
	}

	fmt.Printf("\n✅ Release %s completed successfully!\n", version)
	return nil
}
