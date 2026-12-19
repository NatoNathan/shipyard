package config

import (
	"fmt"
	"path/filepath"

	"github.com/NatoNathan/shipyard/internal/fileutil"
	"github.com/spf13/viper"
	"gopkg.in/yaml.v3"
)

// Load loads the configuration from a file using Viper and resolves its
// `extends` (see LoadWithOptions).
func Load(configPath string) (*Config, error) {
	return LoadWithOptions(configPath, LoadOptions{})
}

// LoadWithOptions is Load with explicit options.
//
// Remote configs listed in `extends` are fetched and merged beneath the local
// config before defaults are applied and the result is validated, so the
// "at least one package" rule applies to the merged config only. Any failure to
// resolve a remote config is an error: there is no fallback to the local file.
func LoadWithOptions(configPath string, opts LoadOptions) (*Config, error) {
	v := viper.New()
	v.SetConfigFile(configPath)
	return loadViper(v, "", opts, true)
}

// LoadLocal loads the local config file exactly as written: `extends` is
// parsed but not resolved, nothing is fetched and defaults are not applied.
func LoadLocal(configPath string) (*Config, error) {
	v := viper.New()
	v.SetConfigFile(configPath)
	return loadViper(v, "", LoadOptions{}, false)
}

// LoadFromDir loads the configuration from a directory
// It looks for shipyard.yaml, shipyard.yml, shipyard.json, or shipyard.toml
// First checks .shipyard/ subdirectory, then the root directory
func LoadFromDir(dir string) (*Config, error) {
	return LoadFromDirWithOptions(dir, LoadOptions{})
}

// LoadFromDirWithOptions is LoadFromDir with explicit options.
func LoadFromDirWithOptions(dir string, opts LoadOptions) (*Config, error) {
	return loadViper(dirViper(dir), dir, opts, true)
}

// LoadLocalFromDir is LoadLocal for a project directory.
func LoadLocalFromDir(dir string) (*Config, error) {
	return loadViper(dirViper(dir), dir, LoadOptions{}, false)
}

func dirViper(dir string) *viper.Viper {
	v := viper.New()
	v.SetConfigName("shipyard")
	// Check .shipyard/ subdirectory first (standard location)
	v.AddConfigPath(filepath.Join(dir, ".shipyard"))
	// Also check root directory (alternative location)
	v.AddConfigPath(dir)
	v.SetConfigType("yaml") // Will auto-detect format
	return v
}

func loadViper(v *viper.Viper, dir string, opts LoadOptions, resolveExtends bool) (*Config, error) {
	if err := v.ReadInConfig(); err != nil {
		if dir != "" {
			return nil, fmt.Errorf("failed to read config from %s: %w", dir, err)
		}
		return nil, fmt.Errorf("failed to read config: %w", err)
	}

	// Unmarshal into Config struct
	var cfg Config
	if err := v.Unmarshal(&cfg, viper.DecodeHook(decodeHook())); err != nil {
		return nil, fmt.Errorf("failed to unmarshal config: %w", err)
	}

	if resolveExtends {
		// Relative `file` entries are relative to the directory of this file.
		if err := resolve(&cfg, filepath.Dir(v.ConfigFileUsed()), opts); err != nil {
			return nil, fmt.Errorf("failed to resolve extends: %w", err)
		}
	}

	// Apply defaults. A local-only load is shown as written, so it keeps
	// the file's values without defaults.
	result := &cfg
	if resolveExtends {
		result = cfg.WithDefaults()
	}

	// Validate
	if err := result.Validate(); err != nil {
		return nil, fmt.Errorf("invalid config: %w", err)
	}

	return result, nil
}

// FindConfig searches for a shipyard config file in the current directory
// and parent directories up to the repository root
func FindConfig(startDir string) (string, error) {
	dir := startDir

	// Possible config filenames
	names := []string{
		"shipyard.yaml",
		"shipyard.yml",
		"shipyard.json",
		"shipyard.toml",
	}

	// Search up to root
	for {
		for _, name := range names {
			configPath := filepath.Join(dir, ".shipyard", name)
			if fileExists(configPath) {
				return configPath, nil
			}
		}

		// Move to parent directory
		parent := filepath.Dir(dir)
		if parent == dir {
			// Reached root
			break
		}
		dir = parent
	}

	return "", fmt.Errorf("shipyard config not found in %s or parent directories", startDir)
}

func fileExists(path string) bool {
	return fileutil.PathExists(path)
}

// WriteConfig writes the configuration to a YAML file
//
// A config that was produced by resolving `extends` is refused: writing it
// would bake the remote values into the local file. Load the local config
// with LoadLocal / LoadLocalFromDir to edit and write it.
func WriteConfig(cfg *Config, configPath string) error {
	if cfg.Resolution != nil && len(cfg.Resolution.Sources) > 0 {
		return fmt.Errorf("refusing to write a config merged from remote sources; write the local config instead")
	}
	// Marshal config to YAML
	data, err := yaml.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("failed to marshal config: %w", err)
	}

	// Ensure parent directory exists
	dir := filepath.Dir(configPath)
	if err := fileutil.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("failed to create config directory: %w", err)
	}

	// Write atomically
	if err := fileutil.AtomicWrite(configPath, data, 0644); err != nil {
		return fmt.Errorf("failed to write config file: %w", err)
	}

	return nil
}
