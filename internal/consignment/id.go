package consignment

import (
	"crypto/rand"
	"fmt"
	"strings"
	"time"
)

// GenerateID generates a unique consignment ID with format: YYYYMMDD-HHMMSS-random6
// This is the main ID generation function that should be used for creating new consignments
func GenerateID(timestamp time.Time) (string, error) {
	// Format date and time components
	dateTime := timestamp.Format("20060102-150405")

	// Generate 6-character random alphanumeric string (lowercase)
	randomBytes := make([]byte, 6)
	if _, err := rand.Read(randomBytes); err != nil {
		return "", fmt.Errorf("failed to generate random bytes: %w", err)
	}

	// Convert to lowercase alphanumeric (a-z, 0-9)
	const charset = "abcdefghijklmnopqrstuvwxyz0123456789"
	for i := range randomBytes {
		randomBytes[i] = charset[int(randomBytes[i])%len(charset)]
	}

	return fmt.Sprintf("%s-%s", dateTime, string(randomBytes)), nil
}

// ValidateID ensures a consignment ID is safe to use as a file name inside the
// consignments directory. IDs come from user-editable frontmatter and CLI flags
// and are joined into file paths, so anything that could escape the directory
// (path separators, "..", absolute paths) is rejected.
func ValidateID(id string) error {
	if id == "" {
		return fmt.Errorf("consignment ID is required")
	}
	if len(id) > 128 {
		return fmt.Errorf("invalid consignment ID %q: longer than 128 characters", id)
	}
	if strings.Contains(id, "..") {
		return fmt.Errorf("invalid consignment ID %q: must not contain \"..\"", id)
	}
	for i, r := range id {
		isAlnum := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
		if isAlnum || (i > 0 && (r == '-' || r == '_' || r == '.')) {
			continue
		}
		return fmt.Errorf("invalid consignment ID %q: only letters, digits, '-', '_' and '.' are allowed, and it must start with a letter or digit", id)
	}
	return nil
}
