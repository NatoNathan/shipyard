package config

import (
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"

	"github.com/NatoNathan/shipyard/internal/remote"
	"github.com/go-viper/mapstructure/v2"
)

// Defaults for git entries of `extends`.
const (
	// DefaultRemoteConfigPath is the config file looked up in a git
	// repository when an entry names no path.
	DefaultRemoteConfigPath = ".shipyard/shipyard.yaml"
	// DefaultRemoteConfigRef is the ref used when a git entry names none.
	DefaultRemoteConfigRef = remote.DefaultGitRef
)

const checksumPrefix = "sha256:"

var envNameRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// ParseRemoteConfig parses the string form of an `extends` entry:
//
//	https://host/path/shipyard.yaml            a URL
//	https://host/org/repo.git#path@ref         a git repository (also git@host:org/repo.git, ssh://, host/org/repo#path@ref)
//	./base.yaml, ../x/base.yaml, /abs/base.yaml, file:/abs/base.yaml   a local file
//
// For git entries path defaults to .shipyard/shipyard.yaml and ref to main.
func ParseRemoteConfig(value string) (RemoteConfig, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return RemoteConfig{}, errors.New("empty extends entry")
	}
	var rc RemoteConfig
	rc.parseImplied(value)
	return rc, nil
}

// NewRemoteConfig is ParseRemoteConfig for callers that handle bad input
// later: it never fails, and an empty value yields an empty entry.
func NewRemoteConfig(value string) RemoteConfig {
	rc, _ := ParseRemoteConfig(value)
	return rc
}

// UnmarshalYAML implements custom unmarshaling for RemoteConfig. (Viper does
// not call it; the loader uses remoteConfigDecodeHook for that.)
func (rc *RemoteConfig) UnmarshalYAML(unmarshal func(interface{}) error) error {
	var str string
	if err := unmarshal(&str); err == nil {
		parsed, err := ParseRemoteConfig(str)
		if err != nil {
			return err
		}
		*rc = parsed
		return nil
	}
	type rawConfig RemoteConfig
	var raw rawConfig
	if err := unmarshal(&raw); err != nil {
		return err
	}
	*rc = RemoteConfig(raw)
	return nil
}

// remoteConfigDecodeHook lets mapstructure (and so Viper) decode the string
// form of an extends entry into a RemoteConfig.
func remoteConfigDecodeHook() mapstructure.DecodeHookFunc {
	return func(from reflect.Type, to reflect.Type, data interface{}) (interface{}, error) {
		if from.Kind() != reflect.String || to != reflect.TypeOf(RemoteConfig{}) {
			return data, nil
		}
		return ParseRemoteConfig(reflect.ValueOf(data).String())
	}
}

// extendsStringHook decodes `extends: <string>` (a single entry written as a
// string, not a list) without letting the comma-splitting slice hook cut a
// URL apart.
func extendsStringHook() mapstructure.DecodeHookFunc {
	return func(from reflect.Type, to reflect.Type, data interface{}) (interface{}, error) {
		if from.Kind() != reflect.String || to != reflect.TypeOf([]RemoteConfig{}) {
			return data, nil
		}
		rc, err := ParseRemoteConfig(reflect.ValueOf(data).String())
		if err != nil {
			return nil, err
		}
		return []RemoteConfig{rc}, nil
	}
}

// parseImplied detects the entry type from its string form.
func (rc *RemoteConfig) parseImplied(value string) {
	switch {
	case isGitString(value):
		rc.parseGitURL(value)
	case strings.HasPrefix(value, "file://"):
		rc.File = strings.TrimPrefix(value, "file://")
	case strings.HasPrefix(value, "file:"):
		rc.File = strings.TrimPrefix(value, "file:")
	case isLocalPath(value):
		rc.File = value
	default:
		rc.URL = value
	}
}

func isLocalPath(v string) bool {
	return strings.HasPrefix(v, "./") || strings.HasPrefix(v, "../") || strings.HasPrefix(v, "/") ||
		strings.HasPrefix(v, "~") || v == "." || v == ".." || filepath.IsAbs(v) ||
		strings.HasPrefix(v, `.\`) || strings.HasPrefix(v, `..\`)
}

// isGitString reports whether a string names a git repository. A plain URL
// whose host merely contains ".git" (raw.githubusercontent.com) is not one.
func isGitString(v string) bool {
	if strings.HasPrefix(v, "git@") || strings.HasPrefix(v, "ssh://") || strings.HasPrefix(v, "git:") {
		return true
	}
	repo, _, hasFragment := strings.Cut(v, "#")
	if strings.Contains(v, "://") && !hasPrefixFold(v, "https://") && !hasPrefixFold(v, "http://") {
		// file://repo#path style local repositories.
		return hasFragment || strings.HasSuffix(repo, ".git")
	}
	if hasFragment {
		return true
	}
	if i := strings.Index(repo, "://"); i >= 0 {
		repo = repo[i+3:]
	}
	// Strip the query so "x.git?y" is still recognised.
	if i := strings.IndexAny(repo, "?"); i >= 0 {
		repo = repo[:i]
	}
	return strings.HasSuffix(repo, ".git") || strings.Contains(repo, ".git/")
}

func hasPrefixFold(s, prefix string) bool {
	return len(s) >= len(prefix) && strings.EqualFold(s[:len(prefix)], prefix)
}

// parseGitURL extracts git URL, path, and ref from fragment syntax.
func (rc *RemoteConfig) parseGitURL(value string) {
	value = strings.TrimPrefix(value, "git:")
	parts := strings.SplitN(value, "#", 2)
	rc.Git = parts[0]

	if len(parts) == 2 {
		fragment := parts[1]
		if idx := strings.LastIndex(fragment, "@"); idx != -1 {
			rc.Path = fragment[:idx]
			rc.Ref = fragment[idx+1:]
		} else {
			rc.Path = fragment
		}
	}

	if rc.Path == "" {
		rc.Path = DefaultRemoteConfigPath
	}
	if rc.Ref == "" {
		rc.Ref = DefaultRemoteConfigRef
	}
}

// Source converts the entry to a remote.Source. baseDir is the directory of
// the config file containing the entry; it anchors relative file entries.
func (rc RemoteConfig) Source(baseDir string) (remote.Source, error) {
	kinds := 0
	for _, s := range []string{rc.URL, rc.Git, rc.File} {
		if s != "" {
			kinds++
		}
	}
	if kinds != 1 {
		return remote.Source{}, errors.New("an extends entry needs exactly one of url, git or file")
	}
	if rc.Auth != "" && !envNameRe.MatchString(rc.Auth) {
		// Never echo the value: it may be a token pasted by mistake.
		return remote.Source{}, errors.New("auth must be the NAME of an environment variable holding the token, not the token itself")
	}

	var sha string
	if rc.Checksum != "" {
		if rc.URL == "" {
			return remote.Source{}, errors.New("checksum is only supported for url entries")
		}
		hex, ok := strings.CutPrefix(rc.Checksum, checksumPrefix)
		if !ok {
			return remote.Source{}, fmt.Errorf("unsupported checksum %q: only %s<hex> is supported", rc.Checksum, checksumPrefix)
		}
		if len(hex) != 64 {
			return remote.Source{}, errors.New("checksum must be sha256: followed by 64 hexadecimal characters")
		}
		sha = hex
	}

	var (
		src remote.Source
		err error
	)
	switch {
	case rc.URL != "":
		src, err = remote.NewURLSource(rc.URL)
	case rc.Git != "":
		p := rc.Path
		if p == "" {
			p = DefaultRemoteConfigPath
		}
		src, err = remote.NewGitSource(rc.Git, p, rc.Ref)
	default:
		if rc.Auth != "" {
			return remote.Source{}, errors.New("auth is not applicable to file entries")
		}
		p := rc.File
		if !filepath.IsAbs(p) {
			p = filepath.Join(baseDir, filepath.FromSlash(p))
		}
		return remote.NewFileSource(filepath.Clean(p))
	}
	if err != nil {
		return remote.Source{}, err
	}
	src.SHA256 = sha
	src.TokenEnv = rc.Auth
	if err := src.Validate(); err != nil {
		return remote.Source{}, err
	}
	return src, nil
}
