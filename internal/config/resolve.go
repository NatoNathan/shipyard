package config

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/BurntSushi/toml"
	"github.com/NatoNathan/shipyard/internal/remote"
	"github.com/go-viper/mapstructure/v2"
	"github.com/spf13/viper"
	"gopkg.in/yaml.v3"
)

// MaxExtendsDepth is how deep `extends` may nest. The local config's direct
// bases are depth 1.
const MaxExtendsDepth = 5

// OriginLocal is the origin label of values that come from the local config.
const OriginLocal = "local"

// Origin keys (see Config.Origins).
const (
	originTemplatePrefix = "templates."
	originFieldPrefix    = "metadata.fields."
	originPreRelease     = "prerelease"
)

// remoteAllowedKeys are the only top-level keys a remote config may contain.
var remoteAllowedKeys = []string{"templates", "metadata", "prerelease", "extends"}

// refreshConfig is the process-wide state behind the --refresh-config flag.
// It is the one piece of package-level state in config loading: Load and
// LoadFromDir are called from ~15 commands, and threading the flag through all
// of them would touch every call site for a single boolean. Tests and the
// validate/init commands use LoadOptions instead.
var refreshConfig atomic.Bool

// SetRefreshRemote makes the default loaders refetch remote configs (and the
// templates they reference) regardless of cache freshness.
func SetRefreshRemote(v bool) { refreshConfig.Store(v) }

// Warner prints each warning at most once per key (the source). The zero value
// is not usable; use NewWarner.
type Warner struct {
	mu   sync.Mutex
	seen map[string]bool
	out  func(string)
}

// NewWarner creates a Warner that sends first-seen warnings to out.
func NewWarner(out func(string)) *Warner {
	return &Warner{seen: map[string]bool{}, out: out}
}

// Warn emits msg unless a warning for key was already emitted.
func (w *Warner) Warn(key, msg string) {
	if w == nil {
		return
	}
	w.mu.Lock()
	if w.seen[key] {
		w.mu.Unlock()
		return
	}
	w.seen[key] = true
	w.mu.Unlock()
	if w.out != nil {
		w.out(msg)
	}
}

// LoadOptions configure how `extends` is resolved. The zero value gives the
// production behaviour: the cache at remote.DefaultCacheDir(), warnings to
// stderr (once per source per process), refresh as set by SetRefreshRemote.
type LoadOptions struct {
	// Fetcher fetches remote configs and the templates they reference. nil
	// builds one with the cache at remote.DefaultCacheDir() (no cache when the
	// directory cannot be determined).
	Fetcher *remote.Fetcher
	// Refresh forces a refetch of every remote config. The zero value defers
	// to SetRefreshRemote.
	Refresh bool
	// FailOnStale turns "refetch failed, cached copy used" into an error
	// (used by `validate`).
	FailOnStale bool
	// Warner receives stale-cache warnings. nil prints to stderr, once per
	// source per process.
	Warner *Warner
	// Context bounds fetching. nil means context.Background().
	Context context.Context
}

var defaultWarner = NewWarner(func(msg string) { _, _ = fmt.Fprintln(os.Stderr, "warning: "+msg) })

// Resolution records how a config's `extends` was resolved.
type Resolution struct {
	// Sources are the canonical forms of the remote configs that were applied,
	// lowest precedence first (nested bases before the config extending them).
	Sources []string
	// TemplateSources maps a template source string, as it appears in the
	// merged config, to the remote source it must be fetched from (carrying
	// the auth of the remote config it came from). Only winning templates that
	// came from a remote config are listed; templates of the local config are
	// never listed and keep the uncached loader behaviour.
	TemplateSources map[string]remote.Source
	// Fetcher, Refresh and Warner are what the template loader needs to fetch
	// TemplateSources through the same cache as the configs.
	Fetcher *remote.Fetcher
	Refresh bool
	Warner  *Warner

	origins map[string]string
}

// layer is the mergeable part of a config: the sections a remote config may set.
type layer struct {
	templates  TemplateConfig
	metadata   MetadataConfig
	prerelease PreReleaseConfig
	origins    map[string]string        // key -> origin label
	hints      map[string]remote.Source // template slot key -> fetch source
}

func newLayer() *layer {
	return &layer{origins: map[string]string{}, hints: map[string]remote.Source{}}
}

func slotPtrs(t *TemplateConfig) map[string]**TemplateSource {
	return map[string]**TemplateSource{
		"changelog":     &t.Changelog,
		"tagName":       &t.TagName,
		"releaseNotes":  &t.ReleaseNotes,
		"commitMessage": &t.CommitMessage,
	}
}

var slotNames = []string{"changelog", "tagName", "releaseNotes", "commitMessage"}

func templateSet(t *TemplateSource) bool {
	return t != nil && (t.Source != "" || t.Inline != "")
}

func preReleaseSet(p PreReleaseConfig) bool {
	return len(p.Stages) > 0 || p.SnapshotTagTemplate != ""
}

// over returns low overlaid with high: the merge of two layers where high
// wins. Neither input is modified.
func over(low, high *layer) *layer {
	out := newLayer()

	// templates: per slot
	lo, hi, o := slotPtrs(&low.templates), slotPtrs(&high.templates), slotPtrs(&out.templates)
	for _, name := range slotNames {
		key := originTemplatePrefix + name
		switch {
		case templateSet(*hi[name]):
			v := **hi[name]
			*o[name] = &v
			out.origins[key] = high.origins[key]
			if h, ok := high.hints[key]; ok {
				out.hints[key] = h
			}
		case templateSet(*lo[name]):
			v := **lo[name]
			*o[name] = &v
			out.origins[key] = low.origins[key]
			if h, ok := low.hints[key]; ok {
				out.hints[key] = h
			}
		}
	}

	// metadata.fields: by name; replaced fields keep the lower position
	index := map[string]int{}
	for _, f := range low.metadata.Fields {
		index[f.Name] = len(out.metadata.Fields)
		out.metadata.Fields = append(out.metadata.Fields, f)
		out.origins[originFieldPrefix+f.Name] = low.origins[originFieldPrefix+f.Name]
	}
	for _, f := range high.metadata.Fields {
		if i, ok := index[f.Name]; ok {
			out.metadata.Fields[i] = f
		} else {
			index[f.Name] = len(out.metadata.Fields)
			out.metadata.Fields = append(out.metadata.Fields, f)
		}
		out.origins[originFieldPrefix+f.Name] = high.origins[originFieldPrefix+f.Name]
	}

	// prerelease: wholesale
	switch {
	case preReleaseSet(high.prerelease):
		out.prerelease = clonePreRelease(high.prerelease)
		out.origins[originPreRelease] = high.origins[originPreRelease]
	case preReleaseSet(low.prerelease):
		out.prerelease = clonePreRelease(low.prerelease)
		out.origins[originPreRelease] = low.origins[originPreRelease]
	}
	return out
}

func clonePreRelease(p PreReleaseConfig) PreReleaseConfig {
	p.Stages = append([]StageConfig(nil), p.Stages...)
	return p
}

// localLayer is the mergeable part of the local config.
func localLayer(c *Config) *layer {
	l := newLayer()
	l.templates = c.Templates
	l.metadata = c.Metadata
	l.prerelease = c.PreRelease
	for _, name := range slotNames {
		if templateSet(*slotPtrs(&l.templates)[name]) {
			l.origins[originTemplatePrefix+name] = OriginLocal
		}
	}
	for _, f := range c.Metadata.Fields {
		l.origins[originFieldPrefix+f.Name] = OriginLocal
	}
	if preReleaseSet(c.PreRelease) {
		l.origins[originPreRelease] = OriginLocal
	}
	return l
}

// resolver resolves one config's extends tree.
type resolver struct {
	ctx         context.Context
	fetcher     *remote.Fetcher
	refresh     bool
	failOnStale bool
	warner      *Warner
	sources     []string
}

// resolveExtends resolves entries (the `extends` of the local config, or of
// the remote config parent) into one layer. depth is the nesting level of the
// entries (1 for the local config's own), chain the canonical sources of the
// ancestors being resolved.
func (r *resolver) resolveExtends(entries []RemoteConfig, baseDir string, parent *remote.Source, depth int, chain []string) (*layer, error) {
	merged := newLayer()
	parentName := "the local config"
	if parent != nil {
		parentName = parent.Canonical()
	}
	for i, rc := range entries {
		if rc.File != "" && parent != nil && parent.Kind != remote.KindFile {
			return nil, fmt.Errorf("extends[%d] in %s: file entries are only allowed in local or file-sourced configs", i, parentName)
		}
		src, err := rc.Source(baseDir)
		if err != nil {
			return nil, fmt.Errorf("invalid extends[%d] in %s: %w", i, parentName, err)
		}
		// A remote config may not name environment variables to send: that
		// would let it direct any secret of this process to a host of its
		// choosing. Its bases on the same host inherit its own auth instead.
		if parent != nil && parent.Kind != remote.KindFile {
			if rc.Auth != "" {
				return nil, fmt.Errorf("extends[%d] in %s: auth is not allowed in a remote config; entries on the same host inherit its auth", i, parentName)
			}
			if parent.TokenEnv != "" && sameHost(*parent, src) {
				src.TokenEnv = parent.TokenEnv
			}
		}
		canon := src.Canonical()
		if depth > MaxExtendsDepth {
			return nil, fmt.Errorf("extends nests deeper than %d levels at %s (chain: %s)",
				MaxExtendsDepth, canon, strings.Join(append(append([]string{}, chain...), canon), " -> "))
		}
		for _, c := range chain {
			if c == canon {
				return nil, fmt.Errorf("extends cycle: %s", strings.Join(append(append([]string{}, chain...), canon), " -> "))
			}
		}

		doc, err := r.load(src)
		if err != nil {
			return nil, err
		}

		nestedBase := ""
		if src.Kind == remote.KindFile {
			nestedBase = filepath.Dir(src.Path)
		}
		nested, err := r.resolveExtends(doc.Extends, nestedBase, &src, depth+1, append(append([]string{}, chain...), canon))
		if err != nil {
			return nil, err
		}
		own, err := ownLayer(doc, src)
		if err != nil {
			return nil, fmt.Errorf("remote config %s: %w", canon, err)
		}
		r.sources = append(r.sources, canon)
		merged = over(merged, over(nested, own))
	}
	return merged, nil
}

// load fetches, parses and validates one remote config.
func (r *resolver) load(src remote.Source) (*remoteDoc, error) {
	canon := src.Canonical()
	res, err := r.fetcher.Fetch(r.ctx, src, remote.FetchOptions{Refresh: r.refresh})
	if err != nil {
		return nil, fmt.Errorf("remote config %s: %w", canon, err)
	}
	if res.Stale {
		if r.failOnStale {
			return nil, fmt.Errorf("remote config %s: could not be refreshed, only a stale cached copy is available: %s", canon, res.Warning)
		}
		r.warner.Warn(canon, res.Warning)
	}
	doc, err := parseRemoteDoc(src, res.Content)
	if err != nil {
		return nil, fmt.Errorf("remote config %s: %w", canon, err)
	}
	return doc, nil
}

// remoteDoc is the decoded form of a remote config.
type remoteDoc struct {
	Extends    []RemoteConfig   `mapstructure:"extends"`
	Templates  TemplateConfig   `mapstructure:"templates"`
	Metadata   MetadataConfig   `mapstructure:"metadata"`
	PreRelease PreReleaseConfig `mapstructure:"prerelease"`
}

func formatFor(src remote.Source) string {
	p := src.Path
	if src.Kind == remote.KindURL {
		if u, err := url.Parse(src.URL); err == nil {
			p = u.Path
		}
	}
	switch strings.ToLower(path.Ext(filepath.ToSlash(p))) {
	case ".json":
		return "json"
	case ".toml":
		return "toml"
	default: // .yaml, .yml, or anything unrecognised
		return "yaml"
	}
}

func parseRemoteDoc(src remote.Source, content []byte) (*remoteDoc, error) {
	v := viper.New()
	v.SetConfigType(formatFor(src))
	if err := v.ReadConfig(bytes.NewReader(content)); err != nil {
		return nil, fmt.Errorf("failed to parse: %w", err)
	}
	allowed := map[string]bool{}
	for _, k := range remoteAllowedKeys {
		allowed[k] = true
	}
	keys, err := topLevelKeys(formatFor(src), content)
	if err != nil {
		return nil, fmt.Errorf("failed to parse: %w", err)
	}
	var bad []string
	for _, k := range keys {
		if !allowed[strings.ToLower(k)] {
			bad = append(bad, fmt.Sprintf("%q", k))
		}
	}
	if len(bad) > 0 {
		sort.Strings(bad)
		return nil, fmt.Errorf("top-level key %s is not allowed in a remote config (allowed: %s)",
			strings.Join(bad, ", "), strings.Join(remoteAllowedKeys, ", "))
	}
	var doc remoteDoc
	if err := v.UnmarshalExact(&doc, viper.DecodeHook(decodeHook())); err != nil {
		return nil, fmt.Errorf("invalid configuration: %w", err)
	}
	if err := doc.PreRelease.Validate(); err != nil {
		return nil, fmt.Errorf("invalid prerelease configuration: %w", err)
	}
	seen := map[string]bool{}
	for _, f := range doc.Metadata.Fields {
		if f.Name == "" {
			return nil, fmt.Errorf("metadata field name is required")
		}
		if seen[f.Name] {
			return nil, fmt.Errorf("duplicate metadata field: %s", f.Name)
		}
		seen[f.Name] = true
	}
	return &doc, nil
}

// topLevelKeys lists the top-level keys exactly as written. Viper cannot be
// used for this: it lowercases keys and drops empty values (`packages: []`).
func topLevelKeys(format string, content []byte) ([]string, error) {
	var m map[string]interface{}
	var err error
	switch format {
	case "json":
		err = json.Unmarshal(content, &m)
	case "toml":
		err = toml.Unmarshal(content, &m)
	default:
		err = yaml.Unmarshal(content, &m)
	}
	if err != nil {
		return nil, err
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	return keys, nil
}

// decodeHook is Viper's default hook set plus the string form of extends.
func decodeHook() mapstructure.DecodeHookFunc {
	return mapstructure.ComposeDecodeHookFunc(
		extendsStringHook(),
		remoteConfigDecodeHook(),
		mapstructure.StringToTimeDurationHookFunc(),
		mapstructure.StringToSliceHookFunc(","),
	)
}

// ownLayer builds the layer of one remote document: templates with relative
// sources rewritten against src, and provenance labelled with src.
func ownLayer(doc *remoteDoc, src remote.Source) (*layer, error) {
	l := newLayer()
	label := src.Canonical()
	l.templates = doc.Templates
	ptrs := slotPtrs(&l.templates)
	for _, name := range slotNames {
		t := *ptrs[name]
		if !templateSet(t) {
			*ptrs[name] = nil
			continue
		}
		key := originTemplatePrefix + name
		cp := *t
		if cp.Inline == "" {
			rewritten, hint, err := rewriteTemplateSource(src, cp.Source)
			if err != nil {
				return nil, fmt.Errorf("templates.%s: %w", name, err)
			}
			cp.Source = rewritten
			if hint != nil {
				l.hints[key] = *hint
			}
		}
		*ptrs[name] = &cp
		l.origins[key] = label
	}
	l.metadata.Fields = append([]MetadataField(nil), doc.Metadata.Fields...)
	for _, f := range l.metadata.Fields {
		l.origins[originFieldPrefix+f.Name] = label
	}
	if preReleaseSet(doc.PreRelease) {
		l.prerelease = clonePreRelease(doc.PreRelease)
		l.origins[originPreRelease] = label
	}
	return l, nil
}

// rewriteTemplateSource makes a template source of a remote config usable
// from anywhere. Relative sources are resolved against the config's own
// location and rewritten to a form the template loader accepts:
//
//	git:<url>#<path>@<ref>   (git-sourced config)
//	https://...              (URL-sourced config)
//	/absolute/path           (file-sourced config)
//
// Builtins (the builtin: prefix, or the named aliases "changelog" and
// "release-notes"; any other bare name is a file path), inline content (contains a newline), fully qualified
// sources (git:, https://, file:<abs>) and absolute paths pass through. The
// returned hint, when non-nil, says where to fetch the template from through
// the cache, and with which auth.
func rewriteTemplateSource(cfgSrc remote.Source, s string) (string, *remote.Source, error) {
	switch {
	case s == "", strings.HasPrefix(s, "builtin:"), strings.Contains(s, "\n"):
		return s, nil, nil
	case s == "changelog", s == "release-notes":
		// Named aliases for the default builtin templates, not file paths.
		return s, nil, nil
	case strings.HasPrefix(s, "git:"), hasPrefixFold(s, "https://"):
		abs, err := remote.ParseSource(s)
		if err != nil {
			return s, nil, nil // left for the loader to reject with its own message
		}
		if cfgSrc.TokenEnv != "" && sameHost(cfgSrc, abs) {
			abs.TokenEnv = cfgSrc.TokenEnv
		}
		return s, &abs, nil
	case hasPrefixFold(s, "http://"):
		return s, nil, nil // refused by the loader
	}

	rel := strings.TrimPrefix(s, "file:")
	if filepath.IsAbs(rel) || strings.HasPrefix(rel, "/") {
		return s, nil, nil
	}
	res, err := cfgSrc.Resolve(rel)
	if err != nil {
		return "", nil, fmt.Errorf("cannot resolve template %q relative to %s: %w", s, cfgSrc.Canonical(), err)
	}
	switch res.Kind {
	case remote.KindGit:
		return res.Canonical(), &res, nil
	case remote.KindURL:
		return res.URL, &res, nil
	default:
		abs, err := filepath.Abs(res.Path)
		if err != nil {
			return "", nil, err
		}
		return abs, nil, nil
	}
}

// sameHost reports whether two sources live on the same host, so a token meant
// for one is not sent to the other.
func sameHost(a, b remote.Source) bool {
	ha, hb := hostOf(a), hostOf(b)
	return ha != "" && strings.EqualFold(ha, hb)
}

func hostOf(s remote.Source) string {
	u := s.URL
	if s.Kind == remote.KindFile {
		return ""
	}
	if strings.Contains(u, "://") {
		if p, err := url.Parse(u); err == nil {
			return p.Host
		}
		return ""
	}
	// scp-like: [user@]host:path
	if host, _, ok := strings.Cut(u, ":"); ok {
		if _, h, found := strings.Cut(host, "@"); found {
			return h
		}
		return host
	}
	return ""
}

// resolve applies cfg.Extends to cfg (in place): the merged templates,
// metadata and prerelease replace cfg's, and cfg.Resolution is set.
func resolve(cfg *Config, baseDir string, opts LoadOptions) error {
	res := &Resolution{TemplateSources: map[string]remote.Source{}, Warner: opts.Warner, Refresh: opts.Refresh || refreshConfig.Load()}
	if res.Warner == nil {
		res.Warner = defaultWarner
	}
	local := localLayer(cfg)
	final := local

	if len(cfg.Extends) > 0 {
		fetcher := opts.Fetcher
		if fetcher == nil {
			dir, err := remote.DefaultCacheDir()
			if err != nil {
				dir = "" // no cache: fetch every time
			}
			fetcher = remote.NewFetcher(remote.Options{CacheDir: dir})
		}
		ctx := opts.Context
		if ctx == nil {
			ctx = context.Background()
		}
		res.Fetcher = fetcher
		r := &resolver{ctx: ctx, fetcher: fetcher, refresh: res.Refresh, failOnStale: opts.FailOnStale, warner: res.Warner}
		base, err := r.resolveExtends(cfg.Extends, baseDir, nil, 1, nil)
		if err != nil {
			return err
		}
		res.Sources = r.sources
		final = over(base, local)
	}

	cfg.Templates = final.templates
	cfg.Metadata = final.metadata
	cfg.PreRelease = final.prerelease
	res.origins = final.origins
	for _, name := range slotNames {
		key := originTemplatePrefix + name
		if h, ok := final.hints[key]; ok {
			if t := *slotPtrs(&cfg.Templates)[name]; t != nil {
				res.TemplateSources[t.Source] = h
			}
		}
	}
	cfg.Resolution = res
	return nil
}

// Origins returns where the winning value of each template slot, each
// metadata field (keyed "metadata.fields.<name>") and the pre-release section
// ("prerelease") comes from: OriginLocal or the canonical form of a remote
// config source. Only values that are set are listed.
func (c *Config) Origins() map[string]string {
	out := map[string]string{}
	for k, v := range localLayer(c).origins {
		out[k] = v
	}
	if c.Resolution != nil {
		for k, v := range c.Resolution.origins {
			if _, present := out[k]; present {
				out[k] = v
			}
		}
	}
	return out
}

// CheckExtends fetches and validates the given extends entries (and their
// nested bases) exactly as loading a config would, without a local config.
// baseDir anchors relative file entries. Used by `shipyard init --remote`.
func CheckExtends(entries []RemoteConfig, baseDir string, opts LoadOptions) error {
	cfg := &Config{Extends: entries}
	return resolve(cfg, baseDir, opts)
}
