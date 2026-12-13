package main

import (
	"context"
	"fmt"
	"strings"

	"dagger/shipyard/internal/dagger"
)

// providerEnvVars are the GitHub Actions variables npm reads to build its
// SLSA provenance statement. Without them inside the publish container the
// registry rejects the publish with E422, because the statement's workflow,
// repository and commit fields are empty. Only these keys are accepted, so a
// token or other secret in the file is never copied into the container.
var providerEnvVars = []string{
	"GITHUB_EVENT_NAME",
	"GITHUB_REF",
	"GITHUB_REPOSITORY",
	"GITHUB_REPOSITORY_ID",
	"GITHUB_REPOSITORY_OWNER_ID",
	"GITHUB_RUN_ATTEMPT",
	"GITHUB_RUN_ID",
	"GITHUB_SERVER_URL",
	"GITHUB_SHA",
	"GITHUB_WORKFLOW_REF",
	"RUNNER_ENVIRONMENT",
}

// readProviderEnv reads an optional KEY=VALUE file and returns the
// provenance variables it contains.
func readProviderEnv(ctx context.Context, file *dagger.File) (map[string]string, error) {
	if file == nil {
		return map[string]string{}, nil
	}
	contents, err := file.Contents(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to read GitHub env file: %w", err)
	}
	return parseProviderEnv(contents)
}

// parseProviderEnv parses KEY=VALUE lines, keeping only providerEnvVars.
// Unknown keys are ignored; malformed lines are an error.
func parseProviderEnv(contents string) (map[string]string, error) {
	allowed := make(map[string]bool, len(providerEnvVars))
	for _, key := range providerEnvVars {
		allowed[key] = true
	}

	env := map[string]string{}
	for i, line := range strings.Split(contents, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok || key == "" {
			return nil, fmt.Errorf("GitHub env file line %d is not KEY=VALUE", i+1)
		}
		if allowed[key] {
			env[key] = value
		}
	}
	return env, nil
}
