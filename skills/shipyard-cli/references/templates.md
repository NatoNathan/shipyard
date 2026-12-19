# Shipyard Template System

Shipyard uses Go templates for customizable output formats. This document explains the template system and available options.

## Template Types

| Template | Read by | Per package | `source` | `inline` |
|----------|---------|-------------|----------|----------|
| `tagName` | `version` (package tags) | Yes | Yes | Yes |
| `changelog` | `version` (regenerates `CHANGELOG.md`) | No | Yes | Ignored |
| `commitMessage` | `version` commit | No | Yes | Ignored |
| `releaseNotes` | Nothing yet; use `release-notes --template <builtin or file>` | No | - | - |

Every template value is a map (`source:` or `inline:`). A bare string fails to load with
`expected a map or struct, got "string"`. There is no `tagMessage` template: a `tagName` template
whose output has a blank line after the first line produces an annotated tag, with the rest as the
message. Pre-release and snapshot tags come from `prerelease.stages[].tagTemplate` and
`prerelease.snapshotTagTemplate`, not `tagName`.

## Built-in Templates

| Template | Builtins |
|----------|----------|
| `changelog` | `builtin:default`, `builtin:keepachangelog` |
| `tagName` | `builtin:default`, `builtin:go`, `builtin:npm`, `builtin:go-annotated`, `builtin:detailed-annotated` |
| `commitMessage` | `builtin:default`, `builtin:detailed` |
| release notes (`release-notes --template`) | `builtin:default`, `builtin:grouped` |

### Tag builtins

| Builtin | Output |
|---------|--------|
| `builtin:default` | `v1.2.3` (single-package repos only: two packages would collide) |
| `builtin:go` | `my-package/v1.2.3` |
| `builtin:npm` | `my-package@1.2.3` |
| `builtin:go-annotated` | `my-package/v1.2.3` plus a release message (annotated tag) |
| `builtin:detailed-annotated` | `my-package/v1.2.3` plus a dated, per-change message |

`shipyard version` fails if two packages would get the same tag. `shipyard init` writes
`tagName: {inline: "{{ .Package }}/v{{ .Version }}"}` when it finds more than one package.

## Template Configuration

### Global Templates

```yaml
templates:
  changelog:
    source: builtin:keepachangelog
  tagName:
    source: builtin:npm
  commitMessage:
    source: ./templates/commit.tmpl
```

### Package-Specific Templates

Only `tagName` can be overridden per package:

```yaml
packages:
  - name: my-api
    path: packages/api
    ecosystem: npm
    templates:
      tagName:
        inline: "api-v{{ .Version }}"
```

### Inline Templates

```yaml
templates:
  tagName:
    inline: "{{ .Package }}/v{{ .Version }}"
```

## Template Data

These are the values each template receives, taken from the code (`internal/changelog`,
`internal/template`).

### Changelog Template Data

```go
{
  Package:          string          // package name
  LatestVersion:    string          // newest version (stable or pre-release)
  LatestStable:     string          // newest non-pre-release version, or ""
  LatestPreRelease: string          // newest pre-release version, or ""
  Entries: []{                      // every history entry for the package, newest first
    Version, Package, Tag: string
    Timestamp: time.Time
    Consignments: []{ ID, Summary, ChangeType: string; Metadata: map[string]any }
  }
}
```

### Tag Name Template Data

```go
{
  Package:      string     // package name
  Version:      string     // new version
  Consignments: []{ ID, ChangeType, Summary: string; Timestamp: time.Time; Packages: []string; Metadata: map[string]any }
  Date:         time.Time  // now
  Timestamp:    time.Time  // now
  Metadata:     map[string]any // metadata merged across the consignments
}
```

A single-line result is a lightweight tag. A blank line after the first line makes an annotated tag
whose message is everything after it.

### Release Notes Template Data

Used by `release-notes --template` (single version):

```go
{
  Version, Package, Tag: string
  Timestamp: time.Time
  Consignments: []{ ID, Summary, ChangeType: string; Metadata: map[string]any }
}
```

With `--all-versions` the template gets the changelog data above.

### Commit Message Template Data

```go
{
  Packages:     []{ Name, OldVersion, NewVersion, ChangeType: string }
  Consignments: []{ ID, ChangeType, Summary: string; Timestamp: time.Time; Packages: []string; Metadata: map[string]any }
  Date:         time.Time
  Metadata:     map[string]any
}
```

## Template Functions

Shipyard templates have access to Go template functions plus Sprig functions.

> **Git template refs:** `git:<repo>#<path>@<ref>` accepts a branch, a tag, a full 40-character commit hash or a `refs/...` name (default `main`). A bare name that is both a branch and a tag resolves to the branch; use `refs/tags/<name>` for the tag. `<repo>` may be an `https://` or `ssh` URL, or a scheme-less host such as `github.com/org/repo` (meaning `https://github.com/org/repo`). Commit hashes are fetched directly when the server allows it, else via a full clone, so the commit must be reachable from a branch or tag.

> **Remote template trust boundary:** Treat templates loaded from HTTP(S), git, or shared remote configuration as trusted code from that source. By default, Shipyard removes Sprig's environment and DNS helpers (`env`, `expandenv`, `getHostByName`) so templates cannot read process secrets or perform DNS lookups. Environment access is only available when trusted application code explicitly opts in. Remote template downloads must use `https://` (plain `http://` URLs, `git:http://` and `git:git://` clone URLs and redirects that downgrade to `http://` are refused) and use bounded timeouts, response-size limits, and redirect limits; git template sources are shallow-cloned with a timeout and read only normalized in-repository paths.

### String Functions

```
{{.Summary | upper}}        # UPPERCASE
{{.Summary | lower}}        # lowercase
{{.Summary | title}}        # Title Case
{{.Summary | trim}}         # Remove whitespace
{{.Package | replace "-" "_"}}  # String replacement
```

### Collection Functions

```
{{range .Consignments}}     # Iterate
{{len .Consignments}}       # Count
{{index .Consignments 0}}   # Access by index
```

### Conditional Functions

```
{{if eq .ChangeType "major"}}
  ⚠️ BREAKING CHANGE
{{else if eq .ChangeType "minor"}}
  ✨ New Feature
{{else}}
  🐛 Bug Fix
{{end}}
```

### Date Functions

```
{{now | date "2006-01-02"}}          # Current date
{{.Timestamp | date "January 2, 2006"}}  # Format timestamp
```

## Custom Template Examples

### Grouped by Change Type

```go
# {{.Package}} Changelog

{{range $version := .Entries}}
## {{$version.Version}} - {{$version.Timestamp | date "2006-01-02"}}

{{$major := list}}
{{$minor := list}}
{{$patch := list}}
{{range $version.Consignments}}
  {{if eq .ChangeType "major"}}
    {{$major = append $major .}}
  {{else if eq .ChangeType "minor"}}
    {{$minor = append $minor .}}
  {{else}}
    {{$patch = append $patch .}}
  {{end}}
{{end}}

{{if $major}}
### ⚠️ Breaking Changes
{{range $major}}
- {{.Summary}}
{{end}}
{{end}}

{{if $minor}}
### ✨ Features
{{range $minor}}
- {{.Summary}}
{{end}}
{{end}}

{{if $patch}}
### 🐛 Fixes
{{range $patch}}
- {{.Summary}}
{{end}}
{{end}}

{{end}}
```

### With Metadata

```go
# Release Notes: {{.Package}} {{.Version}}

{{range .Consignments}}
## {{.Summary}}

**Change Type:** {{.ChangeType}}
{{if .Metadata.author}}
**Author:** {{.Metadata.author}}
{{end}}
{{if .Metadata.issue}}
**Issue:** {{.Metadata.issue}}
{{end}}

---
{{end}}
```

### Semantic Release Format

```go
# {{.Version}} ({{.Timestamp | date "2006-01-02"}})

{{$features := list}}
{{$fixes := list}}
{{$breaking := list}}

{{range .Consignments}}
  {{if eq .ChangeType "major"}}
    {{$breaking = append $breaking .}}
  {{else if eq .ChangeType "minor"}}
    {{$features = append $features .}}
  {{else}}
    {{$fixes = append $fixes .}}
  {{end}}
{{end}}

{{if $breaking}}
### ⚠ BREAKING CHANGES

{{range $breaking}}
* {{.Summary}}
{{end}}
{{end}}

{{if $features}}
### Features

{{range $features}}
* {{.Summary}}
{{end}}
{{end}}

{{if $fixes}}
### Bug Fixes

{{range $fixes}}
* {{.Summary}}
{{end}}
{{end}}
```

## Testing Templates

### Preview with --preview

```bash
shipyard version --preview
```

Shows how templates will render without applying changes.

### Generate Release Notes

```bash
shipyard release-notes --package my-api --template ./templates/notes.tmpl
```

Renders a release notes template against the latest history entry. Without `--template` the
built-in notes are used.

### Validate Configuration

```bash
shipyard validate
```

Checks template syntax and accessibility.

## Best Practices

- Start with built-in templates
- Customize only when needed
- Store custom templates in `templates/` directory
- Test templates with `--preview`
- Use meaningful section headers
- Include metadata when available
- Keep templates maintainable

## Troubleshooting

### Template Parse Error

```
Error: template: parse error at line 5
```

Check Go template syntax:
- Matching `{{` and `}}`
- Valid function names
- Correct variable references

### Missing Data

```
Error: can't evaluate field X
```

Check template data structure - field may not exist in context.

### Empty Output

Template may have logic that filters out all content - verify conditionals.
