package commands

import (
	"fmt"
	"os"

	"github.com/NatoNathan/shipyard/internal/config"
	"github.com/NatoNathan/shipyard/internal/ecosystem"
	"github.com/NatoNathan/shipyard/internal/errors"
	"github.com/spf13/cobra"
)

// TagsOptions holds the options for the tags command
type TagsOptions struct {
	Format string
	Image  string
	JSON   bool
}

// tagsOutput is the JSON shape of the tags command
type tagsOutput struct {
	Package string   `json:"package"`
	Version string   `json:"version"`
	Tags    []string `json:"tags"`
}

// NewTagsCommand creates the tags command
func NewTagsCommand() *cobra.Command {
	opts := &TagsOptions{}

	cmd := &cobra.Command{
		Use:   "tags <package> [--format docker] [--image name] [--json]",
		Short: "Print artifact tags for a package's current version",
		Long: `Print the tags to publish an artifact under, for the package's current version.

With --format docker (the default), tags come from the package's docker.imageTags
templates (default: full version, major.minor, major, latest). Prereleases get only
their full version, so they never move "latest". Semver "+" build metadata becomes "-".

Shipyard does not build or push images; feed these tags to your build step.`,
		Example: `  # One tag per line
  shipyard tags api-image

  # Fully qualified references for docker buildx
  shipyard tags api-image --image ghcr.io/acme/api

  # JSON
  shipyard tags api-image --json`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			opts.JSON = GetGlobalFlags(cmd).JSON
			return runTags(cmd, args[0], opts)
		},
	}

	cmd.Flags().StringVar(&opts.Format, "format", "docker", "Tag format (docker)")
	cmd.Flags().StringVar(&opts.Image, "image", "", "Image name to prefix tags with (e.g. ghcr.io/acme/api)")

	return cmd
}

func runTags(cmd *cobra.Command, packageName string, opts *TagsOptions) error {
	if opts.Format != "docker" {
		return fmt.Errorf("unsupported format %q (supported: docker)", opts.Format)
	}
	if _, err := os.Stat(".shipyard"); os.IsNotExist(err) {
		return errors.ErrNotInitialized
	}
	projectPath, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("failed to get current directory: %w", err)
	}
	cfg, err := config.LoadFromDir(projectPath)
	if err != nil {
		return fmt.Errorf("failed to load configuration: %w", err)
	}
	pkg, ok := cfg.GetPackage(packageName)
	if !ok {
		return fmt.Errorf("package %q not found in configuration", packageName)
	}

	versions, err := readCurrentVersions(projectPath, cfg, []config.Package{pkg})
	if err != nil {
		return err
	}
	v := versions[pkg.Name]

	tags, err := ecosystem.ImageTags(v, pkg.GetDockerOptions().ImageTags, opts.Image)
	if err != nil {
		return err
	}

	out := cmd.OutOrStdout()
	if opts.JSON {
		return PrintJSON(out, tagsOutput{Package: pkg.Name, Version: v.String(), Tags: tags})
	}
	for _, t := range tags {
		_, _ = fmt.Fprintln(out, t)
	}
	return nil
}
