package commands

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/NatoNathan/shipyard/internal/config"
	"github.com/NatoNathan/shipyard/internal/consignment"
	"github.com/NatoNathan/shipyard/internal/graph"
	"github.com/NatoNathan/shipyard/internal/remote"
	"github.com/NatoNathan/shipyard/internal/ui"
	"github.com/spf13/cobra"
)

// ValidateOutput is the JSON output structure for validate command
type ValidateOutput struct {
	Valid    bool     `json:"valid"`
	Errors   []string `json:"errors"`
	Warnings []string `json:"warnings"`
}

// NewValidateCommand creates the validate command
func NewValidateCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "validate",
		Aliases: []string{"check", "lint"},
		Short:   "Inspect the hull before departure",
		Long: `Validate shipyard configuration, consignment files, and the dependency graph.

Reports any errors or warnings found during validation.

Remote configs listed in "extends" (and the templates they reference) are always
refetched, bypassing the cache. A source that cannot be refreshed is an error
even if a cached copy exists. Unreachable sources, keys a remote config may not
set, extends cycles, nesting deeper than 5 levels and checksum mismatches are
all reported.`,
		Example: `  # Validate everything
  shipyard validate

  # Validate with JSON output
  shipyard validate --json`,
		RunE: func(cmd *cobra.Command, args []string) error {
			globalFlags := GetGlobalFlags(cmd)
			return runValidate(globalFlags)
		},
	}

	return cmd
}

func runValidate(flags GlobalFlags) error {
	cwd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("failed to get current directory: %w", err)
	}
	return runValidateWithDir(cwd, flags, config.LoadOptions{})
}

// runValidateWithDir validates the project. load configures extends
// resolution; Refresh and FailOnStale are always forced on.
func runValidateWithDir(projectPath string, flags GlobalFlags, load config.LoadOptions) error {
	var validationErrors []string
	var warnings []string

	// 1. Load and validate config. Remote sources are always refetched and a
	// stale cached copy counts as a failure.
	load.Refresh = true
	load.FailOnStale = true
	cfg, err := config.LoadFromDirWithOptions(projectPath, load)
	if err != nil {
		validationErrors = append(validationErrors, fmt.Sprintf("config load error: %s", err))
	}
	if cfg != nil {
		validationErrors = append(validationErrors, checkRemoteTemplates(cfg)...)
	}

	if cfg != nil {
		if err := cfg.Validate(); err != nil {
			validationErrors = append(validationErrors, fmt.Sprintf("config validation: %s", err))
		}

		if err := config.ValidateDependencies(cfg); err != nil {
			validationErrors = append(validationErrors, fmt.Sprintf("dependency validation: %s", err))
		}
	}

	// 2. Read consignments and check for parse errors
	if cfg != nil {
		consignmentsPath := cfg.Consignments.Path
		if consignmentsPath == "" {
			consignmentsPath = ".shipyard/consignments"
		}
		consignmentsDir := filepath.Join(projectPath, consignmentsPath)

		if _, err := os.Stat(consignmentsDir); err == nil {
			entries, err := os.ReadDir(consignmentsDir)
			if err != nil {
				validationErrors = append(validationErrors, fmt.Sprintf("consignments directory: %s", err))
			} else {
				for _, entry := range entries {
					if entry.IsDir() || filepath.Ext(entry.Name()) != ".md" {
						continue
					}
					filePath := filepath.Join(consignmentsDir, entry.Name())
					_, err := consignment.ReadConsignment(filePath)
					if err != nil {
						validationErrors = append(validationErrors, fmt.Sprintf("consignment %s: %s", entry.Name(), err))
					}
				}
			}
		}

		// 3. Build dependency graph and check for cycles
		depGraph, err := graph.BuildGraph(cfg)
		if err != nil {
			validationErrors = append(validationErrors, fmt.Sprintf("dependency graph: %s", err))
		} else {
			hasCycles, cycles := graph.DetectCycles(depGraph)
			if hasCycles {
				for _, cycle := range cycles {
					warnings = append(warnings, fmt.Sprintf("dependency cycle detected: %s", strings.Join(cycle, " -> ")))
				}
			}
		}
	}

	valid := len(validationErrors) == 0

	// Output
	if flags.JSON {
		return PrintJSON(os.Stdout, ValidateOutput{
			Valid:    valid,
			Errors:   validationErrors,
			Warnings: warnings,
		})
	}

	if flags.Quiet {
		if !valid {
			return fmt.Errorf("validation failed")
		}
		return nil
	}

	if len(validationErrors) > 0 {
		fmt.Println()
		fmt.Println("Errors:")
		for _, e := range validationErrors {
			fmt.Printf("  - %s\n", ui.SanitizeText(e))
		}
	}

	if len(warnings) > 0 {
		fmt.Println()
		fmt.Println("Warnings:")
		for _, w := range warnings {
			fmt.Printf("  - %s\n", ui.SanitizeText(w))
		}
	}

	fmt.Println()
	if valid {
		fmt.Println(ui.SuccessMessage("Validation passed"))
	} else {
		fmt.Println("Validation failed")
		return fmt.Errorf("validation failed with %d error(s)", len(validationErrors))
	}

	return nil
}

// checkRemoteTemplates refetches the templates that came from remote configs,
// bypassing the cache; a stale copy is a failure.
func checkRemoteTemplates(cfg *config.Config) []string {
	r := cfg.Resolution
	if r == nil || len(r.TemplateSources) == 0 || r.Fetcher == nil {
		return nil
	}
	keys := make([]string, 0, len(r.TemplateSources))
	for k := range r.TemplateSources {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var errs []string
	for _, k := range keys {
		src := r.TemplateSources[k]
		res, err := r.Fetcher.Fetch(context.Background(), src, remote.FetchOptions{Refresh: true})
		switch {
		case err != nil:
			errs = append(errs, fmt.Sprintf("remote template %s: %s", src.Canonical(), err))
		case res.Stale:
			errs = append(errs, fmt.Sprintf("remote template %s: could not be refreshed, only a stale cached copy is available: %s", src.Canonical(), res.Warning))
		}
	}
	return errs
}
