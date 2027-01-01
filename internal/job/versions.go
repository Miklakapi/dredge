package job

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/Miklakapi/dredge/internal/docker"
	"github.com/Miklakapi/dredge/internal/imageref"
	"github.com/Miklakapi/dredge/internal/store"
	"github.com/Miklakapi/dredge/internal/tags"
)

// Registry lists the tags of an image.
type Registry interface {
	Tags(ctx context.Context, ref imageref.Ref) ([]string, error)
}

// watched is an image that runs, by the apps that run it.
type watched struct {
	apps    []string
	details docker.Details
}

// runUpdates looks for newer versions of the images, of the packages of the servers and of
// the dependencies of the repositories. Each is left alone when another fails.
func (j Job) runUpdates(ctx context.Context) error {
	return errors.Join(j.runImageUpdates(ctx), j.runServerUpdates(ctx, ""), j.runRepositoryUpdates(ctx, ""))
}

func (j Job) runImageUpdates(ctx context.Context) error {
	containers, err := j.Docker.RunningContainers()
	if err != nil {
		return err
	}

	return j.checkVersions(ctx, j.watch(docker.Images(containers)), time.Now())
}

// watch groups the images by name. Two builds under one name are one image here.
func (j Job) watch(images []docker.Image) map[string]watched {
	found := map[string]watched{}

	for _, image := range images {
		w, known := found[image.Name]
		if !known {
			w.details = j.details(image)
		}
		for _, app := range image.Apps {
			if !slices.Contains(w.apps, app) {
				w.apps = append(w.apps, app)
			}
		}
		found[image.Name] = w
	}

	return found
}

// Without the details the image is still checked, only its link and version label are missing.
func (j Job) details(image docker.Image) docker.Details {
	details, err := j.Docker.Details(image.ID)
	if err != nil {
		slog.Warn("image details not read", "image", image.Name, "error", err)
	}

	return details
}

// checkVersions looks for newer versions of the running images and logs what is new.
// An image that cannot be checked leaves a note and the run goes on.
func (j Job) checkVersions(ctx context.Context, images map[string]watched, now time.Time) error {
	if j.Registry == nil {
		return nil
	}

	before, err := j.Store.AllVersions()
	if err != nil {
		return err
	}

	var checked []store.Versions

	for _, name := range slices.Sorted(maps.Keys(images)) {
		versions := j.lookUp(ctx, name, before[name], now)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		versions.Source, versions.Version = images[name].details.Source, images[name].details.Version

		logChange(images[name].apps, before[name], versions)
		checked = append(checked, versions)
	}

	return j.Store.SaveVersions(checked)
}

func (j Job) lookUp(ctx context.Context, name string, before store.Versions, now time.Time) store.Versions {
	versions := store.Versions{Image: name, Checked: now}

	ref, err := imageref.Parse(name)
	switch {
	case err != nil:
		versions.Problem = "the name of the image is not recognized"
	case ref.Tag == "":
		versions.Problem = "pinned by digest, so there is no version to follow"
	case !tags.Versioned(ref.Tag):
		versions.Problem = "the tag " + ref.Tag + " holds no version, pin one"
		versions.Floating = true
	default:
		return j.ask(ctx, ref, before, versions)
	}

	return versions
}

// ask keeps what was found earlier when the registry does not answer, so its return
// is not announced as news.
func (j Job) ask(ctx context.Context, ref imageref.Ref, before, versions store.Versions) store.Versions {
	all, err := j.Registry.Tags(ctx, ref)
	if err != nil {
		before.Image, before.Problem = versions.Image, err.Error()
		return before
	}

	versions.Newer, _ = tags.Find(ref.Tag, all) // The tag was checked to hold a version.
	return versions
}

func logChange(apps []string, before, now store.Versions) {
	log := slog.With("apps", strings.Join(apps, ","), "image", now.Image)

	if now.Problem != "" && now.Problem != before.Problem {
		log.Info("image versions not checked", "reason", now.Problem)
	}
	if now.HasUpdate() && now.Newer != before.Newer {
		log.Info("newer image version", "patch", now.Patch, "minor", now.Minor, "major", now.Major)
	}
}
