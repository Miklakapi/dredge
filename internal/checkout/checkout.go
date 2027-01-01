// Package checkout keeps on disk the newest commit of the default branch of a repository.
package checkout

import (
	"context"
	"errors"
	"fmt"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/transport"
	"github.com/go-git/go-git/v5/plumbing/transport/http"
	"github.com/go-git/go-git/v5/storage/memory"
)

// Update downloads into dir only what changed since the last time, and nothing at all when
// the branch did not move. The token is empty for a public repository.
func Update(ctx context.Context, url, token, dir string) error {
	auth := login(token)

	branch, newest, err := defaultBranch(ctx, url, auth)
	if err != nil {
		return err
	}
	if headOf(dir) == newest {
		return nil
	}

	return fetch(ctx, url, auth, dir, branch)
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
	remote := git.NewRemote(memory.NewStorage(), &config.RemoteConfig{Name: git.DefaultRemoteName, URLs: []string{url}})
	refs, err := remote.ListContext(ctx, &git.ListOptions{Auth: auth})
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

// headOf is zero when there is no copy in dir.
func headOf(dir string) plumbing.Hash {
	repository, err := git.PlainOpen(dir)
	if err != nil {
		return plumbing.ZeroHash
	}
	head, err := repository.Head()
	if err != nil {
		return plumbing.ZeroHash
	}

	return head.Hash()
}
