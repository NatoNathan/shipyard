package template

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/NatoNathan/shipyard/internal/fileutil"
	gogit "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/transport"
	gitHttp "github.com/go-git/go-git/v5/plumbing/transport/http"
)

// SourceType represents the type of template source
type SourceType int

const (
	SourceTypeBuiltin SourceType = iota
	SourceTypeFile
	SourceTypeGit
	SourceTypeHTTPS
	SourceTypeInline
)

// TemplateLoader handles loading templates from various sources
type TemplateLoader struct {
	baseDir          string
	cache            map[string]string
	authToken        string
	timeout          time.Duration
	maxResponseBytes int64
	transport        http.RoundTripper // nil uses http.DefaultTransport; overridden in tests
}

const (
	defaultTemplateTimeout          = 30 * time.Second
	defaultTemplateMaxResponseBytes = int64(1 << 20)
	maxTemplateRedirects            = 3
)

// NewTemplateLoader creates a new template loader
func NewTemplateLoader() *TemplateLoader {
	return &TemplateLoader{
		cache:            make(map[string]string),
		timeout:          defaultTemplateTimeout,
		maxResponseBytes: defaultTemplateMaxResponseBytes,
	}
}

// SetBaseDir sets the base directory for resolving relative file paths
func (l *TemplateLoader) SetBaseDir(dir string) {
	l.baseDir = dir
}

// SetAuthToken sets the authentication token for remote sources
func (l *TemplateLoader) SetAuthToken(token string) {
	l.authToken = token
}

// GetAuthToken returns the current authentication token
func (l *TemplateLoader) GetAuthToken() string {
	return l.authToken
}

// SetTimeout sets the timeout for remote operations
func (l *TemplateLoader) SetTimeout(timeout time.Duration) {
	l.timeout = timeout
}

// SetMaxResponseBytes sets the maximum remote template response size.
func (l *TemplateLoader) SetMaxResponseBytes(maxBytes int64) {
	l.maxResponseBytes = maxBytes
}

// Load loads a template from the specified source
// For builtin templates, expectedType specifies which type directory to search
func (l *TemplateLoader) Load(source string, expectedType ...TemplateType) (string, error) {
	// Determine expected type (default to empty for non-builtin)
	var templateType TemplateType
	if len(expectedType) > 0 {
		templateType = expectedType[0]
	}

	// Create cache key including type for builtins
	cacheKey := source
	if templateType != "" {
		cacheKey = fmt.Sprintf("%s:%s", templateType, source)
	}

	// Check cache first
	if cached, ok := l.cache[cacheKey]; ok {
		return cached, nil
	}

	sourceType, target := DetectSourceType(source)

	var content string
	var err error

	switch sourceType {
	case SourceTypeBuiltin:
		if templateType == "" {
			return "", fmt.Errorf("builtin templates require expectedType parameter")
		}
		content, err = l.loadBuiltin(target, templateType)
	case SourceTypeFile:
		content, err = l.loadFile(target)
	case SourceTypeHTTPS:
		content, err = l.loadHTTPS(target)
	case SourceTypeGit:
		content, err = l.loadGit(target)
	case SourceTypeInline:
		content = target // Inline content is the target itself
	default:
		return "", fmt.Errorf("unknown source type for: %s", source)
	}

	if err != nil {
		return "", err
	}

	// Cache the result
	l.cache[cacheKey] = content

	return content, nil
}

// LoadInline loads an inline template (no source prefix parsing)
func (l *TemplateLoader) LoadInline(content string) (string, error) {
	return content, nil
}

// DetectSourceType detects the template source type and extracts the target
func DetectSourceType(source string) (SourceType, string) {
	if source == "" {
		return SourceTypeInline, ""
	}

	// Check for explicit prefixes
	if strings.HasPrefix(source, "builtin:") {
		return SourceTypeBuiltin, strings.TrimPrefix(source, "builtin:")
	}

	if strings.HasPrefix(source, "file:") {
		return SourceTypeFile, strings.TrimPrefix(source, "file:")
	}

	if strings.HasPrefix(source, "git:") {
		return SourceTypeGit, strings.TrimPrefix(source, "git:")
	}

	if strings.HasPrefix(source, "https://") || strings.HasPrefix(source, "http://") {
		return SourceTypeHTTPS, source
	}

	// If contains newlines, treat as inline
	if strings.Contains(source, "\n") {
		return SourceTypeInline, source
	}

	// Otherwise, treat as file path (implicit file:)
	return SourceTypeFile, source
}

// loadBuiltin loads a built-in template of the specified type
func (l *TemplateLoader) loadBuiltin(name string, templateType TemplateType) (string, error) {
	// Remove builtin: prefix if present
	name = strings.TrimPrefix(name, "builtin:")

	// Load from the specified type directory
	return GetBuiltinTemplate(templateType, name)
}

// loadFile loads a template from a file
func (l *TemplateLoader) loadFile(path string) (string, error) {
	// If path is relative and base dir is set, resolve it
	if !filepath.IsAbs(path) && l.baseDir != "" {
		path = filepath.Join(l.baseDir, path)
	}

	content, err := fileutil.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("failed to read template file: %w", err)
	}

	return string(content), nil
}

// loadHTTPS loads a template from an HTTPS URL
func (l *TemplateLoader) loadHTTPS(url string) (string, error) {
	if !strings.HasPrefix(strings.ToLower(url), "https://") {
		return "", fmt.Errorf("refusing to load template from insecure URL %s: use https", url)
	}

	client := &http.Client{
		Timeout:   l.timeout,
		Transport: l.transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= maxTemplateRedirects {
				return fmt.Errorf("stopped after %d redirects", maxTemplateRedirects)
			}
			if req.URL.Scheme != "https" {
				return fmt.Errorf("refusing redirect to insecure URL %s: use https", req.URL)
			}
			if l.authToken != "" && len(via) > 0 {
				if req.URL.Host != via[0].URL.Host {
					return fmt.Errorf("refusing authenticated redirect to different origin")
				}
			}
			return nil
		},
	}

	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return "", fmt.Errorf("failed to create request: %w", err)
	}

	// Add authentication if token is set
	if l.authToken != "" {
		req.Header.Set("Authorization", "Bearer "+l.authToken)
	}

	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("failed to fetch template: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("failed to fetch template: HTTP %d", resp.StatusCode)
	}

	maxBytes := l.maxResponseBytes
	if maxBytes <= 0 {
		maxBytes = defaultTemplateMaxResponseBytes
	}
	if resp.ContentLength > maxBytes {
		return "", fmt.Errorf("template response exceeds maximum size of %d bytes", maxBytes)
	}

	content, err := readLimited(resp.Body, maxBytes)
	if err != nil {
		return "", fmt.Errorf("failed to read response: %w", err)
	}

	return string(content), nil
}

func readLimited(reader io.Reader, maxBytes int64) ([]byte, error) {
	limited := io.LimitReader(reader, maxBytes+1)
	content, err := io.ReadAll(limited)
	if err != nil {
		return nil, err
	}
	if int64(len(content)) > maxBytes {
		return nil, fmt.Errorf("response exceeds maximum size of %d bytes", maxBytes)
	}
	return content, nil
}

// loadGit loads a template from a git repository.
// Format: git:https://github.com/user/repo.git#path/to/template@branch
func (l *TemplateLoader) loadGit(source string) (string, error) {
	gitURL, templatePath, ref := parseGitSource(source)
	if gitURL == "" || templatePath == "" {
		return "", fmt.Errorf("invalid git source format: %s", source)
	}
	if strings.HasPrefix(strings.ToLower(gitURL), "http://") {
		return "", fmt.Errorf("refusing to clone template repository over insecure URL %s: use https", gitURL)
	}
	cleanTemplatePath := filepath.Clean(templatePath)
	if filepath.IsAbs(cleanTemplatePath) || cleanTemplatePath == ".." || strings.HasPrefix(cleanTemplatePath, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("unsafe git template path: %s", templatePath)
	}

	cloneDir, err := os.MkdirTemp("", "shipyard-template-*")
	if err != nil {
		return "", fmt.Errorf("failed to create git template cache: %w", err)
	}
	defer func() { _ = os.RemoveAll(cloneDir) }()

	ctx, cancel := context.WithTimeout(context.Background(), l.timeout)
	defer cancel()

	_, err = gogit.PlainCloneContext(ctx, cloneDir, false, &gogit.CloneOptions{
		URL:           gitURL,
		Depth:         1,
		SingleBranch:  true,
		ReferenceName: referenceNameFor(ref),
		Auth:          l.gitAuth(gitURL),
	})
	if err != nil {
		return "", fmt.Errorf("failed to clone template repository: %w", err)
	}

	templateFile := filepath.Join(cloneDir, cleanTemplatePath)
	resolvedCloneDir, err := filepath.EvalSymlinks(cloneDir)
	if err != nil {
		return "", fmt.Errorf("failed to resolve git clone directory: %w", err)
	}
	resolvedTemplateFile, err := filepath.EvalSymlinks(templateFile)
	if err != nil {
		return "", fmt.Errorf("failed to resolve git template file: %w", err)
	}
	rel, err := filepath.Rel(resolvedCloneDir, resolvedTemplateFile)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("unsafe git template path: %s", templatePath)
	}

	content, err := fileutil.ReadFile(resolvedTemplateFile)
	if err != nil {
		return "", fmt.Errorf("failed to read git template file: %w", err)
	}

	return string(content), nil
}

func referenceNameFor(ref string) plumbing.ReferenceName {
	if ref == "" {
		return ""
	}
	if strings.HasPrefix(ref, "refs/") {
		return plumbing.ReferenceName(ref)
	}
	return plumbing.NewBranchReferenceName(ref)
}

func (l *TemplateLoader) gitAuth(gitURL string) transport.AuthMethod {
	if l.authToken == "" {
		return nil
	}
	if strings.HasPrefix(gitURL, "https://") {
		return &gitHttp.BasicAuth{Username: "token", Password: l.authToken}
	}
	return nil
}

// parseGitSource parses a git source string into components
// Format: https://github.com/user/repo.git#path/to/file@branch
func parseGitSource(source string) (gitURL, path, ref string) {
	// Split on # to separate URL from path+ref
	parts := strings.SplitN(source, "#", 2)
	gitURL = parts[0]

	if len(parts) < 2 {
		// No path specified
		return gitURL, "", "main"
	}

	// Split path and ref on @
	pathRef := parts[1]
	pathRefParts := strings.SplitN(pathRef, "@", 2)
	path = pathRefParts[0]

	if len(pathRefParts) > 1 {
		ref = pathRefParts[1]
	} else {
		ref = "main" // Default branch
	}

	return gitURL, path, ref
}
