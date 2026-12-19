package commands

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/NatoNathan/shipyard/internal/fileutil"

	"github.com/NatoNathan/shipyard/internal/changelog"
	"github.com/NatoNathan/shipyard/internal/config"
	"github.com/NatoNathan/shipyard/internal/consignment"
	"github.com/NatoNathan/shipyard/internal/ecosystem"
	"github.com/NatoNathan/shipyard/internal/git"
	"github.com/NatoNathan/shipyard/internal/graph"
	"github.com/NatoNathan/shipyard/internal/history"
	"github.com/NatoNathan/shipyard/internal/prerelease"
	"github.com/NatoNathan/shipyard/internal/template"
	"github.com/NatoNathan/shipyard/internal/ui"
	"github.com/NatoNathan/shipyard/internal/version"
	"github.com/NatoNathan/shipyard/pkg/semver"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/spf13/cobra"
)

// VersionCommandOptions holds options for the version command
type VersionCommandOptions struct {
	Preview  bool     // --preview: Show changes without applying
	NoCommit bool     // --no-commit: Skip git commit
	NoTag    bool     // --no-tag: Skip git tag creation
	Packages []string // --package: Filter to specific packages
	Verbose  bool     // --verbose: Show detailed output
}

// NewVersionCommand creates the version command
func NewVersionCommand() *cobra.Command {
	opts := &VersionCommandOptions{}

	cmd := &cobra.Command{
		Use:                   "version [command] [-p package]... [--preview] [--no-commit] [--no-tag]",
		DisableFlagsInUseLine: true,
		Aliases:               []string{"bump", "sail"},
		Short:                 "Sail to the next port",
		Long: `Set sail with your cargo and reach the next version port. Navigates the fleet
through calculated routes, updates ship's logs, plants harbor markers (tags),
and archives the voyage in history.

The voyage: Load pending cargo → Chart course with dependency-aware navigation →
Update fleet coordinates → Record in ship's logs → Mark harbors with buoys →
Archive journey in captain's log.`,
		Example: `  # Set sail for all vessels
  shipyard version

  # Preview the route without sailing
  shipyard version --preview

  # Sail specific vessels only
  shipyard version --package core --package api

  # Navigate but don't record the voyage
  shipyard version --no-commit

  # Sail and record, but don't plant harbor markers
  shipyard version --no-tag`,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runVersion(opts)
		},
	}

	// Add flags
	cmd.Flags().BoolVar(&opts.Preview, "preview", false, "Show changes without applying them")
	cmd.Flags().BoolVar(&opts.NoCommit, "no-commit", false, "Skip creating git commit")
	cmd.Flags().BoolVar(&opts.NoTag, "no-tag", false, "Skip creating git tags")
	cmd.Flags().StringSliceVarP(&opts.Packages, "package", "p", []string{}, "Filter to specific packages (can be specified multiple times)")
	cmd.Flags().BoolVarP(&opts.Verbose, "verbose", "v", false, "Show detailed output")

	// Register package name completion
	RegisterPackageCompletions(cmd, "package")

	// Register subcommands
	cmd.AddCommand(NewPrereleaseCommand())
	cmd.AddCommand(NewPromoteCommand())
	cmd.AddCommand(NewSnapshotCommand())

	return cmd
}

// runVersion executes the version command logic in the current directory
func runVersion(opts *VersionCommandOptions) error {
	cwd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("failed to get current directory: %w", err)
	}
	return runVersionWithDir(cwd, opts)
}

// runVersionWithDir executes the version command logic in a specific directory
func runVersionWithDir(projectPath string, opts *VersionCommandOptions) (err error) {
	// Phase 1: Validation and initialization
	if opts.Preview {
		fmt.Println()
		fmt.Println(ui.InfoMessage("Preview Mode (no changes will be applied)"))
		fmt.Println()
	}

	// 1. Load configuration
	cfg, err := config.LoadFromDir(projectPath)
	if err != nil {
		return fmt.Errorf("failed to load configuration: %w", err)
	}

	// 2. Read pending consignments
	consignmentsDir := filepath.Join(projectPath, cfg.Consignments.Path)
	var consignments []*consignment.Consignment
	consignments, err = consignment.ReadPendingConsignments(consignmentsDir, opts.Packages)
	if err != nil {
		return fmt.Errorf("failed to read consignments: %w", err)
	}

	// If no consignments, nothing to do
	if len(consignments) == 0 {
		if opts.Verbose {
			fmt.Println()
			fmt.Println(ui.InfoMessage("No pending consignments found"))
			fmt.Println()
		}
		return nil
	}

	// 3. Build dependency graph
	depGraph, err := graph.BuildGraph(cfg)
	if err != nil {
		return fmt.Errorf("failed to build dependency graph: %w", err)
	}

	// 4. Read current versions for all packages
	currentVersions, err := ReadAllCurrentVersions(projectPath, cfg)
	if err != nil {
		return err
	}

	// 5. Calculate version bumps (with propagation)
	propagator, err := version.NewPropagator(depGraph)
	if err != nil {
		return fmt.Errorf("failed to create propagator: %w", err)
	}
	versionBumps, err := propagator.Propagate(currentVersions, consignments)
	if err != nil {
		return fmt.Errorf("failed to calculate version bumps: %w", err)
	}

	// Preview mode: Show what would change and exit
	if opts.Preview {
		displayPreview(versionBumps, consignments, cfg)
		return nil
	}

	// Refuse to start if unrelated changes are staged: they would end up in
	// the release commit.
	if !opts.NoCommit {
		if err := git.EnsureNothingStaged(projectPath); err != nil {
			return err
		}
	}

	// 6. Apply version bumps to files
	tx := newFileTransaction()
	var originalHeadSet bool
	originalHead := plumbing.ZeroHash
	commitCreated := false
	var createdTags []string
	defer func() {
		// A panic past this point must still undo the partial bump, otherwise
		// version files and history are left modified with no commit.
		if r := recover(); r != nil {
			err = fmt.Errorf("internal error while applying versions: %v", r)
		}
		if err != nil {
			if len(createdTags) > 0 {
				if rollbackErr := git.DeleteTags(projectPath, createdTags); rollbackErr != nil {
					err = fmt.Errorf("%w; additionally failed to delete created tags: %v", err, rollbackErr)
				}
			}
			if commitCreated && originalHeadSet {
				if rollbackErr := git.ResetMixed(projectPath, originalHead); rollbackErr != nil {
					err = fmt.Errorf("%w; additionally failed to roll back git commit: %v", err, rollbackErr)
				}
			}
			if rollbackErr := tx.Rollback(); rollbackErr != nil {
				err = fmt.Errorf("%w; additionally failed to roll back filesystem changes: %v", err, rollbackErr)
			}
		}
	}()

	// Build version map for context: new versions where bumped, current otherwise
	newVersions := make(map[string]semver.Version)
	for pkgName, pkgBump := range versionBumps {
		newVersions[pkgName] = pkgBump.NewVersion
	}
	allNewVersions := mergeVersions(currentVersions, newVersions)

	for _, pkg := range cfg.Packages {
		bump, hasBump := versionBumps[pkg.Name]
		if !hasBump {
			continue
		}

		pkgPath := filepath.Join(projectPath, pkg.Path)

		// Create handler context
		handlerCtx := &ecosystem.HandlerContext{
			AllVersions:   allNewVersions,
			PackageConfig: &pkg,
		}

		handler, err := GetEcosystemHandlerWithContext(pkg, pkgPath, handlerCtx)
		if err != nil {
			return err
		}

		for _, versionFile := range handler.GetVersionFiles() {
			if err := tx.Backup(filepath.Join(pkgPath, versionFile)); err != nil {
				return err
			}
		}

		if err := handler.UpdateVersion(bump.NewVersion); err != nil {
			return fmt.Errorf("failed to update version for %s: %w", pkg.Name, err)
		}

		if opts.Verbose {
			fmt.Println(ui.Dimmed(fmt.Sprintf("Updated %s: %s -> %s", pkg.Name, bump.OldVersion, bump.NewVersion)))
		}
	}

	// 7. Generate tag names (needed for history entries)
	generator := changelog.NewChangelogGenerator()
	generator.SetBaseDir(projectPath)
	generator.SetRemoteTemplates(remoteTemplatesFor(cfg))

	globalTagTemplateSource := "builtin:default"
	globalTagTemplateInline := ""
	if cfg.Templates.TagName != nil {
		switch {
		case cfg.Templates.TagName.Inline != "":
			globalTagTemplateInline = cfg.Templates.TagName.Inline
		case cfg.Templates.TagName.Source != "":
			globalTagTemplateSource = cfg.Templates.TagName.Source
		}
	}

	packageTags := make(map[string]changelog.PackageTag)
	for _, pkg := range cfg.Packages {
		bump, hasBump := versionBumps[pkg.Name]
		if !hasBump {
			continue
		}
		var tagName, tagMsg string
		if pkg.Templates != nil && pkg.Templates.TagName != nil {
			switch {
			case pkg.Templates.TagName.Inline != "":
				tagName, tagMsg, err = generator.GeneratePackageTagWithContext(consignments, pkg.Name, bump.NewVersion, pkg.Templates.TagName.Inline)
			case pkg.Templates.TagName.Source != "":
				tagName, tagMsg, err = generator.GeneratePackageTag(consignments, pkg.Name, bump.NewVersion, pkg.Templates.TagName.Source)
			default:
				if globalTagTemplateInline != "" {
					tagName, tagMsg, err = generator.GeneratePackageTagWithContext(consignments, pkg.Name, bump.NewVersion, globalTagTemplateInline)
				} else {
					tagName, tagMsg, err = generator.GeneratePackageTag(consignments, pkg.Name, bump.NewVersion, globalTagTemplateSource)
				}
			}
		} else {
			if globalTagTemplateInline != "" {
				tagName, tagMsg, err = generator.GeneratePackageTagWithContext(consignments, pkg.Name, bump.NewVersion, globalTagTemplateInline)
			} else {
				tagName, tagMsg, err = generator.GeneratePackageTag(consignments, pkg.Name, bump.NewVersion, globalTagTemplateSource)
			}
		}
		if err != nil {
			return fmt.Errorf("failed to generate tag for package %s: %w", pkg.Name, err)
		}
		packageTags[pkg.Name] = changelog.PackageTag{Name: tagName, Message: tagMsg}
	}
	if err := ensureUniqueTagNames(packageTags); err != nil {
		return err
	}

	// 8. Archive consignments to history with version context
	historyPath := filepath.Join(projectPath, cfg.History.Path)

	var historyEntries []history.Entry
	for _, pkg := range cfg.Packages {
		bump, hasBump := versionBumps[pkg.Name]
		if !hasBump {
			continue
		}

		pkgConsignments := filterConsignmentsForPackage(consignments, pkg.Name)

		historyConsignments := make([]history.Consignment, 0, len(pkgConsignments))
		for _, c := range pkgConsignments {
			historyConsignments = append(historyConsignments, history.Consignment{
				ID:         c.ID,
				Summary:    c.Summary,
				ChangeType: string(c.ChangeType),
				Metadata:   c.Metadata,
			})
		}

		// A package bumped only through propagation or a cycle has no consignment
		// of its own. It still gets a version file change and a tag, so it needs a
		// history entry too, or changelog and release would miss this version.
		if len(historyConsignments) == 0 {
			historyConsignments = append(historyConsignments, history.Consignment{
				Summary:    dependencyBumpSummary(pkg, versionBumps),
				ChangeType: bump.ChangeType,
			})
		}

		tagName := ""
		if tag, exists := packageTags[pkg.Name]; exists {
			tagName = tag.Name
		}

		entry := history.Entry{
			Version:      bump.NewVersion.String(),
			Package:      pkg.Name,
			Tag:          tagName,
			Timestamp:    time.Now(),
			Consignments: historyConsignments,
		}
		historyEntries = append(historyEntries, entry)
	}

	if err := tx.Backup(historyPath); err != nil {
		return err
	}
	if err := history.AppendToHistory(historyPath, historyEntries); err != nil {
		return fmt.Errorf("failed to archive consignments: %w", err)
	}

	if opts.Verbose {
		fmt.Println(ui.Dimmed(fmt.Sprintf("Archived %d history entry/entries to history", len(historyEntries))))
	}

	// 9. Generate changelogs (must happen AFTER archiving so current version is in history)
	allEntries, err := history.ReadHistory(historyPath)
	if err != nil {
		return fmt.Errorf("failed to read history for changelog generation: %w", err)
	}

	for _, pkg := range cfg.Packages {
		_, hasBump := versionBumps[pkg.Name]
		if !hasBump {
			continue
		}

		pkgEntries := history.FilterByPackage(allEntries, pkg.Name)
		if len(pkgEntries) == 0 {
			continue
		}

		templateSource := "changelog"
		if cfg.Templates.Changelog != nil && cfg.Templates.Changelog.Source != "" {
			templateSource = cfg.Templates.Changelog.Source
		}

		changelogContent, err := template.RenderChangelogWithRemote(pkgEntries, templateSource, remoteTemplatesFor(cfg))
		if err != nil {
			return fmt.Errorf("failed to generate changelog for %s: %w", pkg.Name, err)
		}

		changelogPath := filepath.Join(projectPath, pkg.Path, "CHANGELOG.md")
		if err := tx.Backup(changelogPath); err != nil {
			return err
		}
		if err := fileutil.WriteFile(changelogPath, []byte(changelogContent), 0644); err != nil {
			return fmt.Errorf("failed to write changelog for %s: %w", pkg.Name, err)
		}

		if opts.Verbose {
			fmt.Println(ui.Dimmed(fmt.Sprintf("Generated changelog for %s", pkg.Name)))
		}
	}

	// 10. Delete processed consignment files
	for _, c := range consignments {
		consignmentPath := filepath.Join(consignmentsDir, c.ID+".md")
		if err := tx.Backup(consignmentPath); err != nil {
			return err
		}
		if err := os.Remove(consignmentPath); err != nil {
			return fmt.Errorf("failed to delete consignment %s: %w", c.ID, err)
		}
	}

	if opts.Verbose {
		fmt.Println(ui.Dimmed(fmt.Sprintf("Deleted %d consignment file(s)", len(consignments))))
	}

	// 11. Git operations (commit and tag)
	changedPackages := make(map[string]bool)
	for pkgName := range versionBumps {
		changedPackages[pkgName] = true
	}
	filesToStage, err := CollectVersionFiles(projectPath, cfg, changedPackages)
	if err != nil {
		return err
	}

	if _, err := os.Stat(historyPath); err == nil {
		filesToStage = append(filesToStage, historyPath)
	}

	for _, c := range consignments {
		consignmentPath := filepath.Join(consignmentsDir, c.ID+".md")
		filesToStage = append(filesToStage, consignmentPath)
	}

	prereleaseStatePath := filepath.Join(projectPath, ".shipyard", "prerelease.yml")
	if prerelease.Exists(prereleaseStatePath) {
		if err := tx.Backup(prereleaseStatePath); err != nil {
			return err
		}
		// Only the packages released now leave pre-release; others (e.g. when
		// run with --package) keep their stage and counter.
		state, err := prerelease.ReadState(prereleaseStatePath)
		if err != nil {
			return fmt.Errorf("failed to read prerelease state: %w", err)
		}
		for pkgName := range versionBumps {
			delete(state.Packages, pkgName)
		}
		if len(state.Packages) == 0 {
			if err := prerelease.DeleteState(prereleaseStatePath); err != nil {
				return fmt.Errorf("failed to delete prerelease state: %w", err)
			}
			if opts.Verbose {
				fmt.Println(ui.Dimmed("Deleted .shipyard/prerelease.yml"))
			}
		} else if err := prerelease.WriteState(prereleaseStatePath, state); err != nil {
			return fmt.Errorf("failed to update prerelease state: %w", err)
		}
		filesToStage = append(filesToStage, prereleaseStatePath)
	}

	shouldCommit := !opts.NoCommit && len(filesToStage) > 0
	shouldTag := !opts.NoTag && shouldCommit && len(packageTags) > 0

	if shouldCommit || shouldTag {
		originalHead, err = git.HeadHash(projectPath)
		if err != nil {
			return fmt.Errorf("failed to capture git HEAD before version changes: %w", err)
		}
		originalHeadSet = true
	}

	var annotatedTags []struct {
		name    string
		message string
	}
	var lightweightTags []string
	var allTagNames []string

	if shouldTag {
		for pkgName, tag := range packageTags {
			allTagNames = append(allTagNames, tag.Name)
			if tag.Message != "" {
				annotatedTags = append(annotatedTags, struct {
					name    string
					message string
				}{name: tag.Name, message: tag.Message})
			} else {
				lightweightTags = append(lightweightTags, tag.Name)
			}

			if opts.Verbose {
				if tag.Message != "" {
					fmt.Println(ui.Dimmed(fmt.Sprintf("Creating annotated tag for %s: %s", pkgName, tag.Name)))
				} else {
					fmt.Println(ui.Dimmed(fmt.Sprintf("Creating lightweight tag for %s: %s", pkgName, tag.Name)))
				}
			}
		}

		if err := git.EnsureTagsAbsent(projectPath, allTagNames); err != nil {
			return fmt.Errorf("failed to validate tags: %w", err)
		}
	}

	if shouldCommit {
		if err := git.StageFiles(projectPath, filesToStage); err != nil {
			return fmt.Errorf("failed to stage files: %w", err)
		}

		commitTemplateSource := "builtin:default"
		if cfg.Templates.CommitMessage != nil && cfg.Templates.CommitMessage.Source != "" {
			commitTemplateSource = cfg.Templates.CommitMessage.Source
		}

		changelogBumps := make(map[string]changelog.VersionBump)
		for name, bump := range versionBumps {
			changelogBumps[name] = changelog.VersionBump{
				Package:    bump.Package,
				OldVersion: bump.OldVersion,
				NewVersion: bump.NewVersion,
				ChangeType: bump.ChangeType,
			}
		}

		commitMessage, err := generator.GenerateCommitMessage(consignments, changelogBumps, commitTemplateSource)
		if err != nil {
			return fmt.Errorf("failed to generate commit message: %w", err)
		}

		if err := git.CreateCommit(projectPath, commitMessage); err != nil {
			return fmt.Errorf("failed to create commit: %w", err)
		}
		commitCreated = true

		if opts.Verbose {
			fmt.Println(ui.Dimmed(fmt.Sprintf("Created commit with %d file(s)", len(filesToStage))))
		}
	}

	if shouldTag {
		for _, tag := range annotatedTags {
			if err := git.CreateAnnotatedTag(projectPath, tag.name, tag.message); err != nil {
				return fmt.Errorf("failed to create annotated tag %s: %w", tag.name, err)
			}
			createdTags = append(createdTags, tag.name)
		}

		for _, tagName := range lightweightTags {
			if err := git.CreateLightweightTag(projectPath, tagName); err != nil {
				return fmt.Errorf("failed to create lightweight tag %s: %w", tagName, err)
			}
			createdTags = append(createdTags, tagName)
		}

		if opts.Verbose {
			fmt.Println(ui.Dimmed(fmt.Sprintf("Created %d tag(s)", len(packageTags))))
		}
	}

	// Success summary
	fmt.Println()
	fmt.Println(ui.SuccessMessage(fmt.Sprintf("Versioned %d package(s)", len(versionBumps))))
	var summaryRows [][]string
	for _, pkg := range cfg.Packages {
		if bump, ok := versionBumps[pkg.Name]; ok {
			summaryRows = append(summaryRows, []string{
				pkg.Name,
				bump.OldVersion.String(),
				bump.NewVersion.String(),
			})
		}
	}
	fmt.Println(ui.Table([]string{"Package", "Old Version", "New Version"}, summaryRows))

	return nil
}

// ensureUniqueTagNames fails when two packages render the same tag name, which
// happens in a monorepo whose tag template doesn't include the package name.
func ensureUniqueTagNames(packageTags map[string]changelog.PackageTag) error {
	owners := make(map[string][]string)
	for pkgName, tag := range packageTags {
		owners[tag.Name] = append(owners[tag.Name], pkgName)
	}
	for tagName, pkgs := range owners {
		if len(pkgs) > 1 {
			sort.Strings(pkgs)
			return fmt.Errorf("packages %s would all be tagged %q; use a tag template that includes the package name, e.g. templates.tagName.inline: %q",
				strings.Join(pkgs, ", "), tagName, monorepoTagTemplate)
		}
	}
	return nil
}

// dependencyBumpSummary describes why a package without consignments of its own
// was bumped, naming the bumped packages it depends on.
func dependencyBumpSummary(pkg config.Package, versionBumps map[string]version.VersionBump) string {
	var deps []string
	for _, dep := range pkg.Dependencies {
		if b, ok := versionBumps[dep.Package]; ok && dep.Package != pkg.Name {
			deps = append(deps, fmt.Sprintf("%s %s", dep.Package, b.NewVersion))
		}
	}
	if len(deps) == 0 {
		return "Version bumped alongside related packages"
	}
	sort.Strings(deps)
	return "Updated dependencies: " + strings.Join(deps, ", ")
}

// filterConsignmentsForPackage returns consignments that affect the given package
func filterConsignmentsForPackage(consignments []*consignment.Consignment, packageName string) []*consignment.Consignment {
	var filtered []*consignment.Consignment
	for _, c := range consignments {
		if slices.Contains(c.Packages, packageName) {
			filtered = append(filtered, c)
		}
	}
	return filtered
}

// displayPreview shows what changes would be made without applying them
func displayPreview(versionBumps map[string]version.VersionBump, consignments []*consignment.Consignment, cfg *config.Config) {
	// Convert version bumps to PackageChange structs for preview display
	var changes []ui.PackageChange

	previewKeys := make([]string, 0, len(versionBumps))
	for k := range versionBumps {
		previewKeys = append(previewKeys, k)
	}
	sort.Strings(previewKeys)
	for _, pkgName := range previewKeys {
		bump := versionBumps[pkgName]
		// Get consignments for this package
		pkgConsignments := filterConsignmentsForPackage(consignments, pkgName)

		// Extract change summaries
		var changeSummaries []string
		for _, c := range pkgConsignments {
			changeSummaries = append(changeSummaries, c.Summary)
		}

		changes = append(changes, ui.PackageChange{
			Name:       pkgName,
			OldVersion: bump.OldVersion,
			NewVersion: bump.NewVersion,
			ChangeType: string(bump.ChangeType),
			Changes:    changeSummaries,
		})
	}

	// Display the preview
	preview := ui.RenderPreview(changes)
	fmt.Println(preview)
	fmt.Println()
	fmt.Println(ui.InfoMessage("Run without --preview to apply these changes"))
	fmt.Println()
}
