package remote

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/transport"
	githttp "github.com/go-git/go-git/v5/plumbing/transport/http"
	"github.com/go-git/go-git/v5/storage/memory"

	"github.com/NatoNathan/shipyard/internal/fileutil"
)

// fetchGit clones (shallowly where possible) the repository at the source's
// ref into a temporary directory and returns the content of the file.
func (f *Fetcher) fetchGit(ctx context.Context, src Source, token string) ([]byte, error) {
	cleanPath := filepath.Clean(filepath.FromSlash(src.Path))
	if err := checkRelPath(src.Path); err != nil {
		return nil, fmt.Errorf("unsafe git path: %s", src.Path)
	}

	dir, err := os.MkdirTemp("", "shipyard-remote-*")
	if err != nil {
		return nil, fmt.Errorf("failed to create temporary clone directory: %w", err)
	}
	defer func() { _ = os.RemoveAll(dir) }()

	auth := gitAuth(src.URL, token)
	if IsCommitHash(src.Ref) {
		err = cloneCommit(ctx, dir, src.URL, strings.ToLower(src.Ref), auth)
	} else {
		err = cloneRef(ctx, dir, src.URL, src.Ref, auth)
	}
	if err != nil {
		return nil, err
	}
	return f.readCheckedFile(dir, cleanPath, src.Path)
}

// readCheckedFile reads rel from the clone, refusing symlinks that resolve
// outside it and files above the size limit.
func (f *Fetcher) readCheckedFile(cloneDir, rel, display string) ([]byte, error) {
	resolvedDir, err := filepath.EvalSymlinks(cloneDir)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve git clone directory: %w", err)
	}
	resolvedFile, err := filepath.EvalSymlinks(filepath.Join(cloneDir, rel))
	if err != nil {
		return nil, fmt.Errorf("failed to resolve git file %s: %w", display, err)
	}
	r, err := filepath.Rel(resolvedDir, resolvedFile)
	if err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) {
		return nil, fmt.Errorf("unsafe git path: %s", display)
	}
	info, err := os.Stat(resolvedFile)
	if err != nil {
		return nil, fmt.Errorf("failed to read git file %s: %w", display, err)
	}
	if info.IsDir() {
		return nil, fmt.Errorf("git path %s is a directory", display)
	}
	if info.Size() > f.maxBytes {
		return nil, fmt.Errorf("content exceeds maximum size of %d bytes", f.maxBytes)
	}
	content, err := fileutil.ReadFile(resolvedFile)
	if err != nil {
		return nil, fmt.Errorf("failed to read git file %s: %w", display, err)
	}
	return content, nil
}

// cloneRef clones a branch, tag or refs/... name. For a bare name the
// repository's advertised refs decide: a branch of that name wins over a tag.
func cloneRef(ctx context.Context, dir, repoURL, ref string, auth transport.AuthMethod) error {
	opts := &git.CloneOptions{URL: repoURL, Depth: 1, SingleBranch: true, Auth: auth}
	switch {
	case ref == "":
		// remote HEAD
	case strings.HasPrefix(ref, "refs/"):
		opts.ReferenceName = plumbing.ReferenceName(ref)
	default:
		name, err := resolveBareRef(ctx, repoURL, ref, auth)
		if err != nil {
			return err
		}
		opts.ReferenceName = name
	}
	if _, err := git.PlainCloneContext(ctx, dir, false, opts); err != nil {
		return fmt.Errorf("failed to clone repository: %w", err)
	}
	return nil
}

// resolveBareRef lists the remote refs and maps a bare name onto
// refs/heads/<name> (preferred) or refs/tags/<name>.
func resolveBareRef(ctx context.Context, repoURL, ref string, auth transport.AuthMethod) (plumbing.ReferenceName, error) {
	rem := git.NewRemote(memory.NewStorage(), &config.RemoteConfig{Name: "origin", URLs: []string{repoURL}})
	refs, err := rem.ListContext(ctx, &git.ListOptions{Auth: auth})
	if err != nil {
		return "", fmt.Errorf("failed to list repository refs: %w", err)
	}
	branch, tag := plumbing.NewBranchReferenceName(ref), plumbing.NewTagReferenceName(ref)
	var haveTag bool
	for _, r := range refs {
		switch r.Name() {
		case branch:
			return branch, nil
		case tag:
			haveTag = true
		}
	}
	if haveTag {
		return tag, nil
	}
	return "", fmt.Errorf("ref %q not found in repository: no such branch or tag", ref)
}

// cloneCommit materializes the given commit in dir. It first tries a direct,
// depth-1 fetch of the hash (needs a server that allows fetching unadvertised
// objects: allow-tip-sha1-in-want or allow-reachable-sha1-in-want). Otherwise
// it falls back to a full clone of all branches and tags and checks the commit
// out, which only works when the commit is reachable from an advertised ref.
func cloneCommit(ctx context.Context, dir, repoURL, hash string, auth transport.AuthMethod) error {
	err := fetchCommitDirect(ctx, dir, repoURL, hash, auth)
	if err == nil {
		return nil
	}
	if ctx.Err() != nil {
		return fmt.Errorf("failed to fetch commit %s: %w", hash, ctx.Err())
	}
	// Reset the directory for the fallback.
	if rerr := os.RemoveAll(dir); rerr != nil {
		return rerr
	}
	if merr := os.MkdirAll(dir, 0o700); merr != nil {
		return merr
	}
	repo, cerr := git.PlainCloneContext(ctx, dir, false, &git.CloneOptions{URL: repoURL, Auth: auth, Tags: git.AllTags})
	if cerr != nil {
		return fmt.Errorf("failed to clone repository: %w", cerr)
	}
	return checkoutCommit(repo, hash, fmt.Errorf("direct fetch failed (%v)", err))
}

func fetchCommitDirect(ctx context.Context, dir, repoURL, hash string, auth transport.AuthMethod) error {
	repo, err := git.PlainInit(dir, false)
	if err != nil {
		return err
	}
	if _, err := repo.CreateRemote(&config.RemoteConfig{Name: "origin", URLs: []string{repoURL}}); err != nil {
		return err
	}
	err = repo.FetchContext(ctx, &git.FetchOptions{
		RemoteName: "origin",
		RefSpecs:   []config.RefSpec{config.RefSpec("+" + hash + ":refs/shipyard/pinned")},
		Depth:      1,
		Auth:       auth,
		Tags:       git.NoTags,
	})
	if err != nil && !errors.Is(err, git.NoErrAlreadyUpToDate) {
		return err
	}
	return checkoutCommit(repo, hash, nil)
}

func checkoutCommit(repo *git.Repository, hash string, prior error) error {
	h := plumbing.NewHash(hash)
	if _, err := repo.CommitObject(h); err != nil {
		msg := fmt.Sprintf("commit %s not found: the server does not allow fetching it directly and it is not reachable from any branch or tag", hash)
		if prior != nil {
			msg += "; " + prior.Error()
		}
		return errors.New(msg)
	}
	wt, err := repo.Worktree()
	if err != nil {
		return err
	}
	if err := wt.Checkout(&git.CheckoutOptions{Hash: h, Force: true}); err != nil {
		return fmt.Errorf("failed to check out commit %s: %w", hash, err)
	}
	return nil
}

// gitAuth returns basic auth for https repositories when a token is set.
// Other transports (ssh uses the user's agent) get no explicit auth.
func gitAuth(repoURL, token string) transport.AuthMethod {
	if token == "" || !hasPrefixFold(repoURL, "https://") {
		return nil
	}
	return &githttp.BasicAuth{Username: "token", Password: token}
}
