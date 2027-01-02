package job

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/Miklakapi/dredge/internal/checkout"
	"github.com/Miklakapi/dredge/internal/dependencies"
	"github.com/Miklakapi/dredge/internal/imageref"
	"github.com/Miklakapi/dredge/internal/store"
	"github.com/Miklakapi/dredge/internal/tags"
)

// Releases lists the versions of a package in its public registry, and of Go itself.
type Releases interface {
	Go(ctx context.Context, path string) ([]string, error)
	Npm(ctx context.Context, name string) ([]string, error)
	Pypi(ctx context.Context, name string) ([]string, error)
	Packagist(ctx context.Context, name string) ([]string, error)
	GoItself(ctx context.Context) ([]string, error)
}

// released remembers the versions of a package, as many repositories use the same ones.
type released map[dependencies.Dependency][]string

// runRepositoryUpdates looks for newer versions of the direct dependencies of the repositories
// and logs what is new. Only the named one is checked, when there is a name.
func (j Job) runRepositoryUpdates(ctx context.Context, only string) error {
	if j.Releases == nil || j.Copies == nil {
		return nil
	}

	repositories, err := j.Store.Repositories()
	if err != nil {
		return err
	}
	before, err := j.Store.AllRepositoryUpdates()
	if err != nil {
		return err
	}

	// The others keep what was found, as the save replaces everything.
	var saved []store.RepositoryUpdates
	known := released{}
	for _, repository := range repositories {
		last, checked := before[repository.Name]
		if only != "" && repository.Name != only {
			if checked {
				saved = append(saved, last)
			}
			continue
		}

		updates := j.repositoryUpdates(ctx, repository, last, known)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if listed, err := j.stillListed(repository); err != nil || !listed {
			if err != nil {
				return err
			}
			continue // Removed or replaced in the meantime.
		}

		logRepositoryUpdates(last, updates)
		saved = append(saved, updates)
	}

	return j.Store.SaveRepositoryUpdates(saved)
}

// repositoryUpdates keeps what was found earlier where it cannot look now, so its return
// is not announced as news.
func (j Job) repositoryUpdates(ctx context.Context, repository store.Repository, before store.RepositoryUpdates, known released) store.RepositoryUpdates {
	before.Repository = repository.Name

	direct, problems, err := j.directDependencies(ctx, repository)
	if err != nil {
		before.Problem = err.Error()
		return before
	}

	updates := store.RepositoryUpdates{Repository: repository.Name, Checked: time.Now()}
	for _, dependency := range direct {
		if !tags.Versioned(dependency.Version) {
			problems = append(problems, dependency.Label()+" names no version")
			continue
		}
		versions, err := j.versionsOf(ctx, dependency, known)
		if err != nil {
			problems = append(problems, dependency.Label()+": "+err.Error())
			updates.Packages = append(updates.Packages, upgradesOf(before.Packages, dependency)...)
			continue
		}

		// The version was just checked to hold numbers.
		newer, _ := findNewer(dependency, versions)
		if newer != (tags.Newer{}) {
			updates.Packages = append(updates.Packages, store.Upgrade{Name: dependency.Label(), Current: dependency.Version, Newer: newer})
		}
	}
	updates.Problem = strings.Join(problems, ", ")

	return updates
}

// The tags of images and actions tell by their shape what can replace them, unlike releases.
func findNewer(dependency dependencies.Dependency, versions []string) (tags.Newer, error) {
	if dependency.Ecosystem == dependencies.Image || dependency.Ecosystem == dependencies.Action {
		return tags.Find(dependency.Version, versions)
	}

	return tags.FindRelease(dependency.Version, versions)
}

func (j Job) directDependencies(ctx context.Context, repository store.Repository) ([]dependencies.Dependency, []string, error) {
	dir, err := j.download(ctx, repository)
	if err != nil {
		return nil, nil, err
	}

	// Unlike os.DirFS it does not follow a link which leads out of the repository.
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, nil, err
	}
	defer root.Close()

	return dependencies.Direct(root.FS())
}

// A Go module under the address of a token is private, so only its own server is asked
// about it, and the public registry never learns its name.
func (j Job) versionsOf(ctx context.Context, dependency dependencies.Dependency, known released) ([]string, error) {
	if versions, ok := known[dependency]; ok {
		return versions, nil
	}

	var versions []string
	var err error
	switch dependency.Ecosystem {
	case dependencies.Npm:
		versions, err = j.Releases.Npm(ctx, dependency.Name)
	case dependencies.Pypi:
		versions, err = j.Releases.Pypi(ctx, dependency.Name)
	case dependencies.Composer:
		versions, err = j.Releases.Packagist(ctx, dependency.Name)
	case dependencies.GoItself:
		versions, err = j.Releases.GoItself(ctx)
	case dependencies.Image:
		versions, err = j.imageTags(ctx, dependency)
	case dependencies.Action:
		versions, err = j.tagsOf(ctx, "https://"+dependency.Name)
	case dependencies.Go:
		address := "https://" + withoutMajor(dependency.Name)
		token, tokenErr := j.Store.GitToken(address)
		switch {
		case tokenErr != nil:
			err = tokenErr
		case token != "":
			versions, err = checkout.Tags(ctx, address, token)
		default:
			versions, err = j.Releases.Go(ctx, dependency.Name)
		}
	default:
		err = errors.New("unknown ecosystem")
	}

	if err == nil {
		known[dependency] = versions
	}

	return versions, err
}

func (j Job) imageTags(ctx context.Context, image dependencies.Dependency) ([]string, error) {
	ref, err := imageref.Parse(image.Name + ":" + image.Version)
	if err != nil {
		return nil, err
	}

	return j.Registry.Tags(ctx, ref)
}

// tagsOf asks the server of a repository, with its token when there is one.
func (j Job) tagsOf(ctx context.Context, address string) ([]string, error) {
	token, err := j.Store.GitToken(address)
	if err != nil {
		return nil, err
	}

	return checkout.Tags(ctx, address, token)
}

// The repository of example.com/lib/v2 is example.com/lib.
func withoutMajor(module string) string {
	base, major, found := cutLast(module, "/v")
	if found && major != "" && strings.Trim(major, "0123456789") == "" {
		return base
	}

	return module
}

func cutLast(text, separator string) (before, after string, found bool) {
	i := strings.LastIndex(text, separator)
	if i < 0 {
		return text, "", false
	}

	return text[:i], text[i+len(separator):], true
}

func upgradesOf(packages []store.Upgrade, dependency dependencies.Dependency) []store.Upgrade {
	return slices.DeleteFunc(slices.Clone(packages), func(u store.Upgrade) bool {
		return u.Name != dependency.Label() || u.Current != dependency.Version
	})
}

func logRepositoryUpdates(before, now store.RepositoryUpdates) {
	log := slog.With("repository", now.Repository)

	if now.Problem != "" && now.Problem != before.Problem {
		log.Info("dependency versions not checked", "reason", now.Problem)
	}
	if len(now.Packages) > 0 && !slices.Equal(before.Packages, now.Packages) {
		log.Info("newer dependency versions", "packages", len(now.Packages))
	}
}
