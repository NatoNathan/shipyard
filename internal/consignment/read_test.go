package consignment

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReadConsignment(t *testing.T) {
	tests := []struct {
		name         string
		content      string
		wantID       string
		wantPackages []string
		wantType     string
		wantSummary  string
		wantErr      bool
	}{
		{
			name: "valid consignment with all fields",
			content: `---
id: "20260130-143022-a1b2c3"
timestamp: "2026-01-30T14:30:22Z"
packages:
  - "core"
  - "api-client"
changeType: "minor"
metadata:
  author: "dev@example.com"
  issue: "JIRA-123"
---

# Added OAuth2 support

This change implements OAuth2 authentication.

## Details

- Implemented OAuth2 client
- Added token refresh logic
`,
			wantID:       "20260130-143022-a1b2c3",
			wantPackages: []string{"core", "api-client"},
			wantType:     "minor",
			wantSummary:  "# Added OAuth2 support",
			wantErr:      false,
		},
		{
			name: "minimal consignment",
			content: `---
id: "20260130-150000-xyz123"
timestamp: "2026-01-30T15:00:00Z"
packages:
  - "core"
changeType: "patch"
---

Fixed bug in validation
`,
			wantID:       "20260130-150000-xyz123",
			wantPackages: []string{"core"},
			wantType:     "patch",
			wantSummary:  "Fixed bug in validation",
			wantErr:      false,
		},
		{
			name:    "missing frontmatter",
			content: `This is just plain text without frontmatter`,
			wantErr: true,
		},
		{
			name: "invalid YAML frontmatter",
			content: `---
id: "test"
packages: invalid syntax here
---
Content`,
			wantErr: true,
		},
		{
			name: "missing required field (packages)",
			content: `---
id: "20260130-150000-xyz123"
timestamp: "2026-01-30T15:00:00Z"
changeType: "patch"
---
Content`,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Create temp file with consignment content
			tmpDir := t.TempDir()
			filePath := filepath.Join(tmpDir, "test.md")
			require.NoError(t, os.WriteFile(filePath, []byte(tt.content), 0644))

			// Read consignment
			consignment, err := ReadConsignment(filePath)

			if tt.wantErr {
				assert.Error(t, err)
				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.wantID, consignment.ID)
			assert.Equal(t, tt.wantPackages, consignment.Packages)
			assert.Equal(t, tt.wantType, string(consignment.ChangeType))
			assert.Contains(t, consignment.Summary, tt.wantSummary)
		})
	}
}

func TestReadConsignmentWithMetadata(t *testing.T) {
	content := `---
id: "test-id"
timestamp: "2026-01-30T14:30:22Z"
packages:
  - "core"
changeType: "minor"
metadata:
  author: "alice@example.com"
  issue: "FEAT-123"
  breaking: false
  tags:
    - "authentication"
    - "security"
---
Content here
`

	tmpDir := t.TempDir()
	filePath := filepath.Join(tmpDir, "test.md")
	require.NoError(t, os.WriteFile(filePath, []byte(content), 0644))

	consignment, err := ReadConsignment(filePath)
	require.NoError(t, err)

	// Check metadata
	assert.Equal(t, "alice@example.com", consignment.Metadata["author"])
	assert.Equal(t, "FEAT-123", consignment.Metadata["issue"])
	assert.Equal(t, false, consignment.Metadata["breaking"])

	tags, ok := consignment.Metadata["tags"].([]interface{})
	require.True(t, ok, "tags should be array")
	assert.Len(t, tags, 2)
}

func TestReadConsignmentTimestampParsing(t *testing.T) {
	tests := []struct {
		name      string
		timestamp string
		wantErr   bool
	}{
		{
			name:      "valid ISO 8601",
			timestamp: "2026-01-30T14:30:22Z",
			wantErr:   false,
		},
		{
			name:      "valid with timezone",
			timestamp: "2026-01-30T14:30:22-08:00",
			wantErr:   false,
		},
		{
			name:      "invalid format",
			timestamp: "2026/01/30 14:30:22",
			wantErr:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			content := `---
id: "test-id"
timestamp: "` + tt.timestamp + `"
packages:
  - "core"
changeType: "patch"
---
Content
`
			tmpDir := t.TempDir()
			filePath := filepath.Join(tmpDir, "test.md")
			require.NoError(t, os.WriteFile(filePath, []byte(content), 0644))

			consignment, err := ReadConsignment(filePath)

			if tt.wantErr {
				assert.Error(t, err)
				return
			}

			require.NoError(t, err)
			assert.False(t, consignment.Timestamp.IsZero())
		})
	}
}

func TestReadAllConsignments(t *testing.T) {
	tmpDir := t.TempDir()
	consignmentDir := filepath.Join(tmpDir, ".shipyard", "consignments")
	require.NoError(t, os.MkdirAll(consignmentDir, 0755))

	// Create multiple consignments
	consignments := []string{
		"20260130-143022-a1b2c3.md",
		"20260130-150000-xyz123.md",
		"20260130-160000-def456.md",
	}

	for _, name := range consignments {
		content := `---
id: "` + name[:len(name)-3] + `"
timestamp: "2026-01-30T14:30:22Z"
packages:
  - "core"
changeType: "patch"
---
Test content for ` + name
		filePath := filepath.Join(consignmentDir, name)
		require.NoError(t, os.WriteFile(filePath, []byte(content), 0644))
	}

	// Read all consignments
	result, err := ReadAllConsignments(consignmentDir)
	require.NoError(t, err)
	assert.Len(t, result, 3)

	// Verify consignments are sorted by timestamp (or ID)
	assert.Equal(t, consignments[0][:len(consignments[0])-3], result[0].ID)
}

func TestReadAllConsignments_MissingDirectoryIsEmpty(t *testing.T) {
	consignmentDir := filepath.Join(t.TempDir(), ".shipyard", "consignments")

	result, err := ReadAllConsignments(consignmentDir)

	require.NoError(t, err)
	assert.Empty(t, result)
}

func TestReadAllConsignments_NonDirectoryPathReturnsError(t *testing.T) {
	consignmentDir := filepath.Join(t.TempDir(), "consignments")
	require.NoError(t, os.WriteFile(consignmentDir, []byte("not a directory"), 0644))

	result, err := ReadAllConsignments(consignmentDir)

	assert.Error(t, err)
	assert.Nil(t, result)
}

func TestReadAllConsignmentsWithFilter(t *testing.T) {
	tmpDir := t.TempDir()
	consignmentDir := filepath.Join(tmpDir, ".shipyard", "consignments")
	require.NoError(t, os.MkdirAll(consignmentDir, 0755))

	// Create consignments for different packages
	testCases := []struct {
		filename string
		packages []string
	}{
		{"c1.md", []string{"core"}},
		{"c2.md", []string{"api"}},
		{"c3.md", []string{"core", "api"}},
		{"c4.md", []string{"web"}},
	}

	for _, tc := range testCases {
		content := `---
id: "` + tc.filename[:len(tc.filename)-3] + `"
timestamp: "2026-01-30T14:30:22Z"
packages:`
		for _, pkg := range tc.packages {
			content += "\n  - \"" + pkg + "\""
		}
		content += `
changeType: "patch"
---
Content`
		filePath := filepath.Join(consignmentDir, tc.filename)
		require.NoError(t, os.WriteFile(filePath, []byte(content), 0644))
	}

	// Read with package filter
	result, err := ReadAllConsignmentsFiltered(consignmentDir, []string{"core"})
	require.NoError(t, err)

	// Should include c1 (core only) and c3 (core+api)
	assert.Len(t, result, 2)
}

func TestReadConsignmentErrorHandling(t *testing.T) {
	t.Run("nonexistent file", func(t *testing.T) {
		_, err := ReadConsignment("/nonexistent/path.md")
		assert.Error(t, err)
	})

	t.Run("directory instead of file", func(t *testing.T) {
		tmpDir := t.TempDir()
		_, err := ReadConsignment(tmpDir)
		assert.Error(t, err)
	})

	t.Run("empty file", func(t *testing.T) {
		tmpDir := t.TempDir()
		filePath := filepath.Join(tmpDir, "empty.md")
		require.NoError(t, os.WriteFile(filePath, []byte(""), 0644))

		_, err := ReadConsignment(filePath)
		assert.Error(t, err)
	})
}

func TestReadConsignment_RejectsPathTraversalID(t *testing.T) {
	ids := []string{"../../README", "../outside", "nested/id", "/abs/path"}
	for _, id := range ids {
		t.Run(id, func(t *testing.T) {
			tmpDir := t.TempDir()
			content := "---\nid: \"" + id + "\"\ntimestamp: 2026-01-01T00:00:00Z\npackages: [app]\nchangeType: patch\n---\n\nlooks harmless\n"
			filePath := filepath.Join(tmpDir, "evil.md")
			require.NoError(t, os.WriteFile(filePath, []byte(content), 0644))

			_, err := ReadConsignment(filePath)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "invalid consignment ID")
		})
	}
}

// Regression: with CRLF line endings the frontmatter delimiter check failed and
// the whole YAML block ended up in the summary.
func TestReadConsignment_CRLF(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.md")
	content := "---\r\nid: 20260101-000000-aaaaaa\r\ntimestamp: 2026-01-01T00:00:00Z\r\npackages: [core]\r\nchangeType: minor\r\n---\r\n\r\nCore feature\r\nsecond line\r\n"
	require.NoError(t, os.WriteFile(path, []byte(content), 0644))

	c, err := ReadConsignment(path)
	require.NoError(t, err)
	assert.Equal(t, "Core feature\nsecond line", c.Summary)
}

// Releases must not silently drop an invalid consignment.
func TestReadPendingConsignments_FailsOnInvalidFile(t *testing.T) {
	dir := t.TempDir()
	valid := "---\nid: 20260101-000000-aaaaaa\ntimestamp: 2026-01-01T00:00:00Z\npackages: [core]\nchangeType: minor\n---\n\nOk\n"
	invalid := "---\nid: 20260101-000000-bbbbbb\ntimestamp: 2026-01-01T00:00:00Z\npackages: [core]\nchangeType: Minor\n---\n\nTypo in change type\n"
	require.NoError(t, os.WriteFile(filepath.Join(dir, "a.md"), []byte(valid), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "b.md"), []byte(invalid), 0644))

	_, err := ReadPendingConsignments(dir, nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "b.md")
	assert.Contains(t, err.Error(), "invalid changeType")

	require.NoError(t, os.Remove(filepath.Join(dir, "b.md")))
	cs, err := ReadPendingConsignments(dir, []string{"core"})
	require.NoError(t, err)
	assert.Len(t, cs, 1)
}

func TestReadPendingConsignments_ErrorIsSanitized(t *testing.T) {
	dir := t.TempDir()
	invalid := "---\nid: 20260101-000000-bbbbbb\ntimestamp: 2026-01-01T00:00:00Z\npackages: [core]\nchangeType: \"\\e]0;pwned\\a\"\n---\n\nbad\n"
	invalid = strings.Replace(invalid, "\\e", "\x1b", 1)
	invalid = strings.Replace(invalid, "\\a", "\x07", 1)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "b.md"), []byte(invalid), 0644))

	_, err := ReadPendingConsignments(dir, nil)
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "\x1b")
	assert.NotContains(t, err.Error(), "\x07")
}
