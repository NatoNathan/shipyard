# Custom Metadata

Reference for consignment metadata: field definitions, validation, templates and filters. Verified against the CLI.

Consignments can carry extra fields beyond the summary and change type: a ticket ID, the owning team, a migration note. Shipyard stores them in the consignment, keeps them in `.shipyard/history.json` when you run `shipyard version`, and hands them to your templates. You can also filter release notes by them.

This page covers what metadata does today, then walks through common uses.

## How it works

1. You define fields in `.shipyard/shipyard.yaml` under `metadata.fields` (optional).
2. You set values with `shipyard add --metadata key=value` (`-m`, repeatable), or answer prompts in interactive `shipyard add`.
3. `add` validates the values against the field definitions and writes them, typed, into the consignment frontmatter.
4. `shipyard version` copies each consignment's metadata into its history entry.
5. Changelog, release-notes, tag and commit-message templates read it as `.Metadata`.
6. `shipyard release-notes --filter key=value` keeps only consignments whose metadata matches.

```yaml
# .shipyard/shipyard.yaml
metadata:
  fields:
    - name: issue
      description: Ticket ID, for example WEB-123
      required: true
      pattern: "^[A-Z]+-[0-9]+$"
```

```bash
shipyard add -p web -t minor -s "Add login" -m issue=WEB-12
```

```markdown
---
id: 20261213-144217-4tpgxu
timestamp: "2026-12-13T14:42:17Z"
packages:
    - web
changeType: minor
metadata:
    issue: WEB-12
---

Add login
```

## Field definitions

| Property | Applies to | Meaning |
| --- | --- | --- |
| `name` | all | Key used in `--metadata name=value` and in templates. Case-sensitive. Names like `issue` can be read as `.Metadata.issue`; names with `-` or other non-identifier characters need `index .Metadata "ticket-id"`. |
| `type` | all | `string` (default), `int`, `list` or `map`. |
| `required` | all | `add` fails if the field is missing or empty, unless it has a `default`, which is then written instead. |
| `default` | all | Written to the consignment when the field is left out (required or not). See [Defaults](#defaults). |
| `description` | all | Shown in interactive prompts. |
| `allowedValues` | string | The value must be one of these. Interactive `add` shows a picker. |
| `pattern` | string | Go regular expression. It is not anchored, so write `^...$` to match the whole value. |
| `minLength`, `maxLength` | string | Length limits. |
| `min`, `max` | int | Range limits. |
| `itemType` | list | `string` (default) or `int`. |
| `minItems`, `maxItems` | list | Item count limits. |

Types are stored as real YAML types, so `risk: 3` is a number and `labels` is a YAML list:

| Type | Command line | Stored as |
| --- | --- | --- |
| `string` | `-m team=web` | `team: web` |
| `int` | `-m risk=3` | `risk: 3` |
| `list` | `-m labels=ui,auth` | `labels: [ui, auth]` |
| `map` | `-m 'owners={"web":"ana"}'` | `owners: {web: ana}` |

Each `-m` takes one whole `key=value`, commas included. A list value can be comma-separated or a JSON array; a map value must be a JSON object, so quote it for your shell.

> **Before v0.8.1:** Up to v0.8.0, `--metadata` split its value on commas, so `-m labels=ui,auth` failed with `invalid metadata format: auth`. The workaround was CSV quoting: `-m '"labels=ui,auth"'`. Drop that quoting on newer versions, or the key will include a literal `"`.

## Validation rules

- Validation only runs in `shipyard add`. A consignment you write or edit by hand is not checked against `metadata.fields`, and `shipyard validate` does not check field definitions either. A bad `pattern` or unknown `type` shows up as an error the first time someone runs `add` with that field.
- Keys that are not defined in `metadata.fields` are accepted and stored as plain strings. Defining fields does not lock the set of keys.
- With no `metadata.fields` at all, anything goes and every value is a string.
- Errors name the field, for example `validation failed for issue: "web-1" does not match pattern ^[A-Z]+-[0-9]+$` or `validation failed for team: "ops" not in allowed values: [platform web data]`.

### Defaults

When a field with a `default` is left out, `add` writes the default into the consignment, then validates it like any other value. That applies to optional fields too, so every new consignment carries the field. An explicit value always wins. In interactive `add`, the default is shown as placeholder text, and skipping the prompt gives you the default.

Defaults only apply when the consignment is created. Consignments written before you added a default, or by hand, don't get it, so templates can still fall back: `{{ .Metadata.team | default "platform" }}`.

> **Before v0.8.1:** Up to v0.8.0, defaults let a required field pass validation but were never written to the consignment.

## In templates

Every consignment in a template context has a `Metadata` map:

| Template | Where metadata is |
| --- | --- |
| Changelog | `.Entries[].Consignments[].Metadata` |
| Release notes | `.Consignments[].Metadata` |
| Tag (`tagName`) and commit message | `.Consignments[].Metadata`, plus `.Metadata`, all consignments merged |

The merged `.Metadata` is a plain merge: when two consignments set the same key, the one read last wins. Use it for values you expect to be the same on every consignment; loop over `.Consignments` otherwise.

Consignments without a field are common, so guard reads with `with` or `if`. Printing a missing key directly gives `<no value>`:

```gotemplate
{{ range .Consignments }}- {{ .Summary }}{{ with .Metadata.issue }} ({{ . }}){{ end }}
{{ end }}
```

Builtins that already read metadata:

- `builtin:keepachangelog` (changelog) appends `(#<issue>)`, or a link when `issueUrl` is also set.
- `builtin:go-annotated` (tag) prints `author` after each change.
- `builtin:detailed-annotated` (tag) prints `author` and `issue`.

## Common uses

### Link changes to tickets

Require a ticket ID on every change and let the Keep a Changelog builtin print it:

```yaml
metadata:
  fields:
    - name: issue
      description: Ticket ID, for example WEB-123
      required: true
      pattern: "^[A-Z]+-[0-9]+$"
    - name: issueUrl
      description: Link to the ticket
      pattern: "^https://"

templates:
  changelog:
    source: builtin:keepachangelog
```

```bash
shipyard add -p web -t patch -s "Fix logout redirect" \
  -m issue=WEB-31 -m issueUrl=https://jira.example.com/browse/WEB-31
```

The changelog line becomes `- Fix logout redirect ([#WEB-31](https://jira.example.com/browse/WEB-31))`. If you would rather not type the URL each time, leave `issueUrl` out and build the link in your own changelog template. Changelog templates get one entry per version under `.Entries`:

```gotemplate
# Changelog
{{ range .Entries }}
## {{ .Version }}
{{ range .Consignments }}- {{ .Summary }}{{ with .Metadata.issue }} ([{{ . }}](https://jira.example.com/browse/{{ . }})){{ end }}
{{ end }}{{ end }}
```

Changelog templates are only read from files (`source:`), not `inline:`, so save this as `.shipyard/templates/changelog.tmpl` and set `templates.changelog.source` to that path. For single-version release notes (`shipyard release-notes --template <file>`), drop the outer `range .Entries`: release-notes templates get `.Consignments` directly.

### Release notes per team

Give every change an owner, then cut notes for one team:

```yaml
metadata:
  fields:
    - name: team
      required: true
      allowedValues: [platform, web, data]
```

```bash
shipyard add -p api -t minor -s "Add rate limiting" -m team=platform
shipyard version
shipyard release-notes -p api --filter team=platform
```

How `--filter` behaves:

- Only `string` fields can be filtered; `int`, `list` and `map` fields return an error.
- With `allowedValues`, a value outside the list is an error, which catches typos.
- A key not in `metadata.fields` still works, with a warning. Filtering on an optional field also warns.
- Matching is exact and case-sensitive. Several `--filter` flags must all match.
- If nothing matches, the default single-version template prints "No changes in this release". With `--all-versions`, versions without matches are skipped; a custom template decides for itself.

### Credit authors in tags

```yaml
metadata:
  fields:
    - name: author
      required: true

packages:
  - name: core
    path: ./core
    ecosystem: go
    templates:
      tagName:
        source: builtin:go-annotated
```

```bash
shipyard add -p core -t patch -s "Fix race in cache" -m author=ana
```

`builtin:go-annotated` creates an annotated `core/v1.2.4` tag whose message lists `- Fix race in cache (ana)`.

### Migration notes for breaking changes

```yaml
metadata:
  fields:
    - name: migration
      description: What users must change
      minLength: 10
```

```gotemplate
{{ range .Consignments }}- {{ .Summary }}
{{- with .Metadata.migration }}
  **Migration:** {{ . }}
{{- end }}
{{ end }}
```

`required` applies to every consignment, not just `major` ones, so leave `migration` optional and check for it in review.

### Reference tickets in the release commit

```gotemplate
chore(release): {{ range .Packages }}{{ .Name }}@{{ .NewVersion }} {{ end }}

{{ range .Consignments }}{{ with .Metadata.issue }}Refs: {{ . }}
{{ end }}{{ end }}
```

Save it as `.shipyard/templates/commit.tmpl` and set `templates.commitMessage.source` to that path. Commit templates get `.Packages` as `Name`, `OldVersion`, `NewVersion` and `ChangeType`.

### Labels and numbers

```yaml
metadata:
  fields:
    - name: labels
      type: list
      maxItems: 5
    - name: risk
      type: int
      min: 1
      max: 5
```

```bash
shipyard add -p web -t minor -s "New checkout" -m labels=ui,payments -m risk=4
```

```gotemplate
{{ range .Consignments }}- {{ .Summary }}{{ with .Metadata.labels }} [{{ join ", " . }}]{{ end }}{{ if ge (int (.Metadata.risk | default 0)) 4 }} (high risk){{ end }}
{{ end }}
```

These can't be used with `--filter`. Use them in templates, or read them from `shipyard status --json --verbose`, which includes each pending consignment's metadata.

## See also

- [configuration.md](./configuration.md) - `metadata.fields` schema
- [templates.md](./templates.md) - template contexts
- [commands.md](./commands.md) - `add --metadata` and `release-notes --filter`
