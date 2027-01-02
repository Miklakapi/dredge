// Package checkout keeps on disk the newest commit of the default branch of a repository.
package checkout

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/transport"
	"github.com/go-git/go-git/v5/plumbing/transport/http"
	"github.com/go-git/go-git/v5/storage/memory"
)

const tagsTimeout = time.Minute

// Copies are the repositories downloaded into Dir, each under its name.
type Copies struct{ Dir string }

// Update downloads only what changed since the last time, and nothing at all when the branch
// did not move. The token is empty for a public repository. It returns where the copy is.
func (c Copies) Update(ctx context.Context, name, url, token string) (string, error) {
	dir := filepath.Join(c.Dir, name)
	return dir, update(ctx, url, token, dir)
}

// KeepOnly deletes the copies of all other repositories.
func (c Copies) KeepOnly(names []string) error {
	entries, err := os.ReadDir(c.Dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}

	for _, entry := range entries {
		if !slices.Contains(names, entry.Name()) {
			if err := os.RemoveAll(filepath.Join(c.Dir, entry.Name())); err != nil {
				return err
			}
		}
	}

	return nil
}

func update(ctx context.Context, url, token, dir string) error {
	auth := login(token)
	if err := dropOther(dir, url); err != nil {
		return err
	}

	branch, newest, err := defaultBranch(ctx, url, auth)
	if err != nil {
		return err
	}
	last := completed(dir)
	if last == newest {
		return nil
	}
	if err := unmark(dir, last); err != nil {
		return err
	}
	if err := fetch(ctx, url, auth, dir, branch); err != nil {
		return err
	}

	return os.WriteFile(marker(dir), []byte(newest.String()), 0o600)
}

// The marker names the commit all whose files were written. git moves its HEAD before that.
func marker(dir string) string {
	return filepath.Join(dir, git.GitDirName, "dredge-complete")
}

// completed is zero when there is no whole copy in dir.
func completed(dir string) plumbing.Hash {
	content, err := os.ReadFile(marker(dir))
	if err != nil {
		return plumbing.ZeroHash
	}

	return plumbing.NewHash(string(content))
}

// unmark takes the marker away before the copy changes. A half written one is deleted whole.
func unmark(dir string, last plumbing.Hash) error {
	if last.IsZero() {
		return os.RemoveAll(dir)
	}

	return os.Remove(marker(dir))
}

// dropOther deletes a copy of another repository, which had this name before.
func dropOther(dir, url string) error {
	repository, err := git.PlainOpen(dir)
	if err != nil {
		return nil // No copy.
	}
	origin, err := repository.Remote(git.DefaultRemoteName)
	if err == nil && origin.Config().URLs[0] == url {
		return nil
	}

	return os.RemoveAll(dir)
}

// Any username goes with a token on GitHub and Gitea.
func login(token string) transport.AuthMethod {
	if token == "" {
		return nil
	}

	return &http.BasicAuth{Username: "git", Password: token}
}

// defaultBranch asks the server for it and its commit, without downloading anything.
func defaultBranch(ctx context.Context, url string, auth transport.AuthMethod) (plumbing.ReferenceName, plumbing.Hash, error) {
	refs, err := listRefs(ctx, url, auth)
	if err != nil {
		return "", plumbing.ZeroHash, err
	}

	byName := map[plumbing.ReferenceName]*plumbing.Reference{}
	for _, ref := range refs {
		byName[ref.Name()] = ref
	}

	if head := byName[plumbing.HEAD]; head != nil && byName[head.Target()] != nil {
		return head.Target(), byName[head.Target()].Hash(), nil
	}

	return "", plumbing.ZeroHash, fmt.Errorf("the server does not tell the default branch")
}

// fetch takes the last commit of the branch, without the history.
func fetch(ctx context.Context, url string, auth transport.AuthMethod, dir string, branch plumbing.ReferenceName) error {
	repository, err := git.PlainOpen(dir)
	if errors.Is(err, git.ErrRepositoryNotExists) {
		_, err = git.PlainCloneContext(ctx, dir, false, &git.CloneOptions{
			URL: url, Auth: auth, ReferenceName: branch, SingleBranch: true, Depth: 1, Tags: git.NoTags,
		})
		return err
	}
	if err != nil {
		return err
	}

	tracked := plumbing.NewRemoteReferenceName(git.DefaultRemoteName, branch.Short())
	err = repository.FetchContext(ctx, &git.FetchOptions{
		RemoteURL: url, Auth: auth, Depth: 1, Tags: git.NoTags, Force: true,
		RefSpecs: []config.RefSpec{config.RefSpec("+" + branch + ":" + tracked)},
	})
	if err != nil && !errors.Is(err, git.NoErrAlreadyUpToDate) {
		return err
	}
	newest, err := repository.Reference(tracked, true)
	if err != nil {
		return err
	}
	worktree, err := repository.Worktree()
	if err != nil {
		return err
	}

	return worktree.Reset(&git.ResetOptions{Commit: newest.Hash(), Mode: git.HardReset})
}

// Tags of the repository, asked from its server without downloading anything.
func Tags(ctx context.Context, url, token string) ([]string, error) {
	// A server which goes silent would hold all the other jobs.
	ctx, cancel := context.WithTimeout(ctx, tagsTimeout)
	defer cancel()

	refs, err := listRefs(ctx, url, login(token))
	if err != nil {
		return nil, err
	}

	var tags []string
	for _, ref := range refs {
		if ref.Name().IsTag() {
			tags = append(tags, ref.Name().Short())
		}
	}

	return tags, nil
}

func listRefs(ctx context.Context, url string, auth transport.AuthMethod) ([]*plumbing.Reference, error) {
	remote := git.NewRemote(memory.NewStorage(), &config.RemoteConfig{Name: git.DefaultRemoteName, URLs: []string{url}})
	return remote.ListContext(ctx, &git.ListOptions{Auth: auth})
}
