package commands

import (
	"fmt"
	"io"
	"os"
	"sort"
	"strings"

	"github.com/NatoNathan/shipyard/internal/config"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
)

// configShowOptions are the non-flag inputs of `config show` (injectable for tests).
type configShowOptions struct {
	// Local prints only the local file as written, without resolving extends.
	Local bool
	// Load configures how extends is resolved.
	Load config.LoadOptions
	// Out is where the config is printed (default os.Stdout).
	Out io.Writer
}

// NewConfigShowCommand creates the config show command
func NewConfigShowCommand() *cobra.Command {
	var local bool
	cmd := &cobra.Command{
		Use:     "show",
		Aliases: []string{"view"},
		Short:   "Read the ship's charter",
		Long: `Display the current shipyard configuration with all defaults applied.

When the configuration extends remote configs, the merged result is shown,
together with where each template, metadata field and the pre-release settings
came from ("local" or the remote source). Use --local to print only the local
file as written, without fetching anything.

Outputs as YAML by default (origins as a trailing comment block), or JSON with
the --json flag (origins as a separate top-level "origins" object).`,
		Example: `  # Show the merged config as YAML
  shipyard config show

  # Show config as JSON, including origins
  shipyard config show --json

  # Show only the local file, without resolving extends
  shipyard config show --local`,
		RunE: func(cmd *cobra.Command, args []string) error {
			globalFlags := GetGlobalFlags(cmd)
			return runConfigShow(globalFlags, local)
		},
	}

	cmd.Flags().BoolVar(&local, "local", false, "show only the local config file, without resolving extends")

	return cmd
}

func runConfigShow(flags GlobalFlags, local bool) error {
	cwd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("failed to get current directory: %w", err)
	}
	return runConfigShowWithDir(cwd, flags, configShowOptions{Local: local})
}

func runConfigShowWithDir(projectPath string, flags GlobalFlags, o configShowOptions) error {
	out := o.Out
	if out == nil {
		out = os.Stdout
	}

	if o.Local {
		cfg, err := config.LoadLocalFromDir(projectPath)
		if err != nil {
			return fmt.Errorf("failed to load configuration: %w", err)
		}
		if flags.JSON {
			return PrintJSON(out, cfg)
		}
		data, err := yaml.Marshal(cfg)
		if err != nil {
			return fmt.Errorf("failed to marshal configuration: %w", err)
		}
		_, err = fmt.Fprint(out, string(data))
		return err
	}

	cfg, err := config.LoadFromDirWithOptions(projectPath, o.Load)
	if err != nil {
		return fmt.Errorf("failed to load configuration: %w", err)
	}

	resolved := cfg.WithDefaults()
	origins := resolved.Origins()

	if flags.JSON {
		// The config keeps its shape; provenance is a sibling key.
		return PrintJSON(out, struct {
			*config.Config
			Origins map[string]string `json:"origins"`
		}{resolved, origins})
	}

	data, err := yaml.Marshal(resolved)
	if err != nil {
		return fmt.Errorf("failed to marshal configuration: %w", err)
	}
	if _, err := fmt.Fprint(out, string(data)); err != nil {
		return err
	}

	// Provenance goes in a trailing comment block so the output stays the
	// config, and stays valid YAML.
	keys := make([]string, 0, len(origins))
	for k := range origins {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	b.WriteString("\n# Origins (where each value comes from):\n")
	for _, k := range keys {
		// A comment must stay on one line.
		b.WriteString("#   " + k + ": " + strings.NewReplacer("\n", " ", "\r", " ").Replace(origins[k]) + "\n")
	}
	_, err = fmt.Fprint(out, b.String())
	return err
}
