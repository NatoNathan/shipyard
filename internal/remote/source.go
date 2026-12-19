// Package remote fetches content (templates, configuration) from remote or
// local sources: https URLs, git repositories and local files. It owns the
// transport-level safety rules (https only, bounded redirects, bounded size,
// no credential leaks) and an optional on-disk cache.
//
// The package deliberately depends on neither internal/config nor
// internal/template so both can import it.
package remote

import (
	"errors"
	"fmt"
	"net/url"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

// Kind identifies the type of a Source.
type Kind int

const (
	// KindURL is a document served over https.
	KindURL Kind = iota + 1
	// KindGit is a file inside a git repository at a given ref.
	KindGit
	// KindFile is a local file path.
	KindFile
)

// DefaultGitRef is used by ParseSource when a git source names no ref.
const DefaultGitRef = "main"

// Source describes where a piece of content lives.
//
// A Source never carries a credential. Authentication is requested by naming
// an environment variable (TokenEnv) or by passing a token in FetchOptions;
// neither is part of the canonical form or the cache key.
type Source struct {
	Kind Kind

	// URL is the https URL (KindURL) or the repository URL (KindGit: https,
	// ssh, scp-like, or a local repository path).
	URL string
	// Path is the file inside the repository (KindGit) or the local file path
	// (KindFile).
	Path string
	// Ref is the git ref (KindGit): a branch, a tag, a full 40-character
	// commit hash or a fully qualified refs/... name. When a bare name is both
	// a branch and a tag, the branch wins.
	Ref string

	// SHA256 is an optional expected checksum (hex) of the content (KindURL
	// only). A mismatch is a hard error. A checksum-pinned source is immutable.
	SHA256 string
	// TokenEnv names the environment variable holding an auth token. Optional.
	TokenEnv string
}

var (
	commitHashRe = regexp.MustCompile(`^[0-9a-fA-F]{40}$`)
	sha256HexRe  = regexp.MustCompile(`^[0-9a-fA-F]{64}$`)
)

// IsCommitHash reports whether ref is a full 40-character commit hash.
func IsCommitHash(ref string) bool { return commitHashRe.MatchString(ref) }

// ParseSource parses the existing string forms:
//
//	https://host/path          (KindURL; plain http is refused)
//	git:<url>#<path>[@<ref>]   (KindGit; ref defaults to DefaultGitRef)
//	file:<path> or a plain path (KindFile)
//
// In a git source the url may be a scheme-less host shorthand such as
// github.com/org/repo, which means https://github.com/org/repo.
func ParseSource(s string) (Source, error) {
	switch {
	case strings.HasPrefix(s, "git:"):
		return parseGit(strings.TrimPrefix(s, "git:"))
	case hasPrefixFold(s, "https://"):
		return NewURLSource(s)
	case hasPrefixFold(s, "http://"):
		return Source{}, insecureURLError("source", s)
	case strings.HasPrefix(s, "file:"):
		return NewFileSource(strings.TrimPrefix(s, "file:"))
	case s == "":
		return Source{}, errors.New("empty source")
	default:
		return NewFileSource(s)
	}
}

// NewURLSource builds a validated https URL source.
func NewURLSource(rawURL string) (Source, error) {
	src := Source{Kind: KindURL, URL: rawURL}
	if err := src.Validate(); err != nil {
		return Source{}, err
	}
	return src.normalized(), nil
}

// NewGitSource builds a validated git source. url may use the scheme-less
// shorthand; an empty ref means DefaultGitRef.
func NewGitSource(repoURL, filePath, ref string) (Source, error) {
	if ref == "" {
		ref = DefaultGitRef
	}
	src := Source{Kind: KindGit, URL: expandGitShorthand(repoURL), Path: filePath, Ref: ref}
	if err := src.Validate(); err != nil {
		return Source{}, err
	}
	return src.normalized(), nil
}

// NewFileSource builds a validated local file source.
func NewFileSource(p string) (Source, error) {
	src := Source{Kind: KindFile, Path: p}
	if err := src.Validate(); err != nil {
		return Source{}, err
	}
	return src, nil
}

func parseGit(spec string) (Source, error) {
	repoURL, rest, found := strings.Cut(spec, "#")
	if !found || repoURL == "" || rest == "" {
		return Source{}, fmt.Errorf("invalid git source format: git:%s (want git:<url>#<path>[@<ref>])", spec)
	}
	filePath, ref, _ := strings.Cut(rest, "@")
	if filePath == "" {
		return Source{}, fmt.Errorf("invalid git source format: git:%s (missing path)", spec)
	}
	return NewGitSource(repoURL, filePath, ref)
}

// expandGitShorthand turns "github.com/org/repo" into
// "https://github.com/org/repo". Anything with a scheme, an scp-like
// "user@host:path" form, or that looks like a filesystem path is unchanged.
func expandGitShorthand(u string) string {
	if u == "" || strings.Contains(u, "://") || strings.Contains(u, ":") ||
		strings.HasPrefix(u, "/") || strings.HasPrefix(u, ".") || strings.HasPrefix(u, "~") ||
		strings.Contains(u, `\`) {
		return u
	}
	host, _, ok := strings.Cut(u, "/")
	if ok && strings.Contains(host, ".") {
		return "https://" + u
	}
	return u
}

func hasPrefixFold(s, prefix string) bool {
	return len(s) >= len(prefix) && strings.EqualFold(s[:len(prefix)], prefix)
}

func insecureURLError(what, u string) error {
	return fmt.Errorf("refusing to load %s from insecure URL %s: use https", what, u)
}

// Validate checks the source is well formed and permitted. It is called by
// the constructors and by Fetch.
func (s Source) Validate() error {
	if s.SHA256 != "" && !sha256HexRe.MatchString(s.SHA256) {
		return errors.New("sha256 must be 64 hexadecimal characters")
	}
	if s.SHA256 != "" && s.Kind != KindURL {
		return errors.New("sha256 is only supported for url sources")
	}
	switch s.Kind {
	case KindURL:
		if hasPrefixFold(s.URL, "http://") {
			return insecureURLError("source", s.URL)
		}
		u, err := url.Parse(s.URL)
		if err != nil {
			return fmt.Errorf("invalid url %q: %w", s.URL, err)
		}
		if !strings.EqualFold(u.Scheme, "https") || u.Host == "" {
			return fmt.Errorf("invalid url %q: only https URLs are supported", s.URL)
		}
		if u.User != nil {
			return fmt.Errorf("invalid url %q: credentials in URLs are not allowed", redactURL(u))
		}
	case KindGit:
		if s.URL == "" || s.Path == "" {
			return errors.New("git source requires a url and a path")
		}
		// http:// and git:// are both unauthenticated plaintext transports.
		if hasPrefixFold(s.URL, "http://") || hasPrefixFold(s.URL, "git://") {
			return insecureURLError("repository", s.URL)
		}
		if strings.Contains(s.URL, "://") {
			u, err := url.Parse(s.URL)
			if err != nil {
				return fmt.Errorf("invalid git url %q: %w", s.URL, err)
			}
			if u.User != nil {
				if _, hasPw := u.User.Password(); hasPw {
					return fmt.Errorf("invalid git url %q: passwords in URLs are not allowed", redactURL(u))
				}
			}
		}
		if err := checkRelPath(s.Path); err != nil {
			return fmt.Errorf("unsafe git path: %s", s.Path)
		}
		if strings.ContainsAny(s.Ref, " \t\n") {
			return fmt.Errorf("invalid git ref %q", s.Ref)
		}
	case KindFile:
		if s.Path == "" {
			return errors.New("file source requires a path")
		}
	default:
		return errors.New("unknown source kind")
	}
	return nil
}

func redactURL(u *url.URL) string {
	c := *u
	c.User = nil
	return c.String()
}

// checkRelPath rejects absolute paths and paths that escape their root.
func checkRelPath(p string) error {
	clean := filepath.Clean(p)
	if filepath.IsAbs(clean) || strings.HasPrefix(p, "/") || clean == ".." ||
		strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return errors.New("unsafe path")
	}
	return nil
}

func (s Source) normalized() Source {
	switch s.Kind {
	case KindURL:
		if u, err := url.Parse(s.URL); err == nil {
			u.Scheme = strings.ToLower(u.Scheme)
			u.Host = strings.ToLower(u.Host)
			u.Fragment = ""
			s.URL = u.String()
		}
		s.SHA256 = strings.ToLower(s.SHA256)
	case KindGit:
		if IsCommitHash(s.Ref) {
			s.Ref = strings.ToLower(s.Ref)
		}
		s.Path = path.Clean(filepath.ToSlash(s.Path))
	}
	return s
}

// Canonical returns the canonical string form of the source: stable across
// equivalent spellings (shorthand vs https, host case, hash case) and free of
// any credential. It identifies the source's location (not its checksum pin)
// and is suitable for cycle detection. It is also the basis of CacheKey.
func (s Source) Canonical() string {
	n := s.normalized()
	switch n.Kind {
	case KindURL:
		return n.URL
	case KindGit:
		return "git:" + n.URL + "#" + n.Path + "@" + n.Ref
	case KindFile:
		return "file:" + filepath.ToSlash(filepath.Clean(n.Path))
	}
	return ""
}

// String implements fmt.Stringer and returns the canonical form.
func (s Source) String() string { return s.Canonical() }

// IsRemote reports whether fetching the source touches the network or a
// repository (everything but KindFile).
func (s Source) IsRemote() bool { return s.Kind == KindURL || s.Kind == KindGit }

// Immutable reports whether the content is pinned: a git source pinned by a
// full commit hash, or a URL source with an expected checksum. Immutable
// sources never go stale in the cache.
func (s Source) Immutable() bool {
	switch s.Kind {
	case KindGit:
		return IsCommitHash(s.Ref)
	case KindURL:
		return s.SHA256 != ""
	}
	return false
}

// Resolve returns the source for a path relative to this source, for use by
// configs that reference sibling files:
//
//   - url:  the URL resolved against this one (same origin enforced)
//   - git:  the same repository and ref, with the path resolved against the
//     directory of this file (it may not escape the repository)
//   - file: the path resolved against the directory of this file; an absolute
//     rel is used as is
//
// Checksum pins are not inherited. TokenEnv is inherited, so authentication
// carries to siblings on the same host.
func (s Source) Resolve(rel string) (Source, error) {
	if rel == "" {
		return Source{}, errors.New("empty relative path")
	}
	switch s.Kind {
	case KindURL:
		base, err := url.Parse(s.URL)
		if err != nil {
			return Source{}, err
		}
		ref, err := url.Parse(rel)
		if err != nil {
			return Source{}, fmt.Errorf("invalid relative url %q: %w", rel, err)
		}
		if ref.IsAbs() || ref.Host != "" {
			return Source{}, fmt.Errorf("%q is not a relative path", rel)
		}
		out := base.ResolveReference(ref)
		out.Fragment = ""
		res := Source{Kind: KindURL, URL: out.String(), TokenEnv: s.TokenEnv}
		if err := res.Validate(); err != nil {
			return Source{}, err
		}
		return res.normalized(), nil
	case KindGit:
		if strings.HasPrefix(rel, "/") || filepath.IsAbs(rel) {
			return Source{}, fmt.Errorf("%q is not a relative path", rel)
		}
		joined := path.Join(path.Dir(filepath.ToSlash(s.Path)), filepath.ToSlash(rel))
		if joined == ".." || strings.HasPrefix(joined, "../") || joined == "." {
			return Source{}, fmt.Errorf("path %q escapes the repository", rel)
		}
		res := Source{Kind: KindGit, URL: s.URL, Path: joined, Ref: s.Ref, TokenEnv: s.TokenEnv}
		if err := res.Validate(); err != nil {
			return Source{}, err
		}
		return res.normalized(), nil
	case KindFile:
		if filepath.IsAbs(rel) {
			return NewFileSource(filepath.Clean(rel))
		}
		return NewFileSource(filepath.Join(filepath.Dir(s.Path), rel))
	}
	return Source{}, errors.New("unknown source kind")
}
