package git

import (
	"fmt"

	gogit "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
)

// CreateAnnotatedTag creates an annotated git tag at HEAD
func CreateAnnotatedTag(repoPath, tagName, message string) error {
	// Open repository
	repo, err := gogit.PlainOpen(repoPath)
	if err != nil {
		return fmt.Errorf("failed to open repository: %w", err)
	}

	// Get HEAD reference
	head, err := repo.Head()
	if err != nil {
		return fmt.Errorf("failed to get HEAD: %w", err)
	}

	// Create annotated tag
	_, err = repo.CreateTag(tagName, head.Hash(), &gogit.CreateTagOptions{
		Tagger:  getCommitAuthor(repo),
		Message: message,
	})
	if err != nil {
		return fmt.Errorf("failed to create tag: %w", err)
	}

	return nil
}

// CreateAnnotatedTags creates multiple annotated git tags at HEAD
// Returns error on first failure (no tags created if any fail)
func CreateAnnotatedTags(repoPath string, tags map[string]string) error {
	// Validate all tags can be created first
	repo, err := gogit.PlainOpen(repoPath)
	if err != nil {
		return fmt.Errorf("failed to open repository: %w", err)
	}

	// Check for existing tags
	for tagName := range tags {
		_, err := repo.Tag(tagName)
		if err == nil {
			return fmt.Errorf("tag already exists: %s", tagName)
		}
	}

	// Create all tags
	for tagName, message := range tags {
		if err := CreateAnnotatedTag(repoPath, tagName, message); err != nil {
			return fmt.Errorf("failed to create tag %s: %w", tagName, err)
		}
	}

	return nil
}

// CreateLightweightTag creates a lightweight git tag at HEAD
func CreateLightweightTag(repoPath, tagName string) error {
	// Open repository
	repo, err := gogit.PlainOpen(repoPath)
	if err != nil {
		return fmt.Errorf("failed to open repository: %w", err)
	}

	// Get HEAD reference
	head, err := repo.Head()
	if err != nil {
		return fmt.Errorf("failed to get HEAD: %w", err)
	}

	// Check if tag already exists
	_, err = repo.Tag(tagName)
	if err == nil {
		return fmt.Errorf("tag already exists: %s", tagName)
	}

	// Create lightweight tag (no tag object, just a reference)
	_, err = repo.CreateTag(tagName, head.Hash(), nil)
	if err != nil {
		return fmt.Errorf("failed to create tag: %w", err)
	}

	return nil
}

// CreateLightweightTags creates multiple lightweight git tags at HEAD
// Returns error on first failure (no tags created if any fail)
func CreateLightweightTags(repoPath string, tagNames []string) error {
	// Validate all tags can be created first
	repo, err := gogit.PlainOpen(repoPath)
	if err != nil {
		return fmt.Errorf("failed to open repository: %w", err)
	}

	// Check for existing tags
	for _, tagName := range tagNames {
		_, err := repo.Tag(tagName)
		if err == nil {
			return fmt.Errorf("tag already exists: %s", tagName)
		}
	}

	// Create all tags
	for _, tagName := range tagNames {
		if err := CreateLightweightTag(repoPath, tagName); err != nil {
			return fmt.Errorf("failed to create tag %s: %w", tagName, err)
		}
	}

	return nil
}

// EnsureTagsAbsent verifies that none of the provided tags already exist.
func EnsureTagsAbsent(repoPath string, tagNames []string) error {
	repo, err := gogit.PlainOpen(repoPath)
	if err != nil {
		return fmt.Errorf("failed to open repository: %w", err)
	}

	for _, tagName := range tagNames {
		if _, err := repo.Tag(tagName); err == nil {
			return fmt.Errorf("tag already exists: %s", tagName)
		} else if err != gogit.ErrTagNotFound {
			return fmt.Errorf("failed to check tag %s: %w", tagName, err)
		}
	}

	return nil
}

// DeleteTags removes local tags, ignoring tags that are already absent.
func DeleteTags(repoPath string, tagNames []string) error {
	repo, err := gogit.PlainOpen(repoPath)
	if err != nil {
		return fmt.Errorf("failed to open repository: %w", err)
	}

	for _, tagName := range tagNames {
		if err := repo.DeleteTag(tagName); err != nil && err != gogit.ErrTagNotFound {
			return fmt.Errorf("failed to delete tag %s: %w", tagName, err)
		}
	}

	return nil
}

// VerifyTagExists checks if a tag exists in the local repository
func VerifyTagExists(repoPath, tagName string) (bool, error) {
	repo, err := gogit.PlainOpen(repoPath)
	if err != nil {
		return false, fmt.Errorf("failed to open repository: %w", err)
	}

	_, err = repo.Tag(tagName)
	if err != nil {
		if err == gogit.ErrTagNotFound {
			return false, nil
		}
		return false, fmt.Errorf("failed to check tag: %w", err)
	}

	return true, nil
}

// VerifyTagPushedToRemote checks if a tag has been pushed to remote
func VerifyTagPushedToRemote(repoPath, remoteName, tagName string) (bool, error) {
	repo, err := gogit.PlainOpen(repoPath)
	if err != nil {
		return false, fmt.Errorf("failed to open repository: %w", err)
	}

	remote, err := repo.Remote(remoteName)
	if err != nil {
		return false, fmt.Errorf("failed to get remote '%s': %w", remoteName, err)
	}

	refs, err := remote.List(&gogit.ListOptions{})
	if err != nil {
		return false, fmt.Errorf("failed to list remote references: %w", err)
	}

	tagRef := fmt.Sprintf("refs/tags/%s", tagName)
	for _, ref := range refs {
		if ref.Name().String() == tagRef {
			return true, nil
		}
	}

	return false, nil
}

// ListTagNames returns the short names of all tags in the repository that
// contains path. Parent directories are searched for the .git directory.
func ListTagNames(path string) ([]string, error) {
	repo, err := gogit.PlainOpenWithOptions(path, &gogit.PlainOpenOptions{DetectDotGit: true})
	if err != nil {
		return nil, fmt.Errorf("failed to open repository: %w", err)
	}

	iter, err := repo.Tags()
	if err != nil {
		return nil, fmt.Errorf("failed to list tags: %w", err)
	}
	defer iter.Close()

	var names []string
	err = iter.ForEach(func(ref *plumbing.Reference) error {
		names = append(names, ref.Name().Short())
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to list tags: %w", err)
	}
	return names, nil
}
