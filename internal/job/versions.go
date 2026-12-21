package job

import (
	"context"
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

// checkVersions looks for newer versions of the running images and logs what is new.
// An image that cannot be checked leaves a note and the run goes on.
func (j Job) checkVersions(ctx context.Context, images []docker.Image, now time.Time) error {
	if j.Registry == nil {
		return nil
	}

	before, err := j.Store.AllVersions()
	if err != nil {
		return err
	}

	apps := appsByImage(images)
	var checked []store.Versions

	for _, name := range slices.Sorted(maps.Keys(apps)) {
		versions := j.lookUp(ctx, name, before[name], now)
		if ctx.Err() != nil {
			return ctx.Err()
		}

		logChange(apps[name], before[name], versions)
		checked = append(checked, versions)
	}

	return j.Store.SaveVersions(checked)
}

func appsByImage(images []docker.Image) map[string][]string {
	apps := map[string][]string{}
	for _, image := range images {
		for _, app := range image.Apps {
			if !slices.Contains(apps[image.Name], app) {
				apps[image.Name] = append(apps[image.Name], app)
			}
		}
	}

	return apps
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
	if now.Newer != (tags.Newer{}) && now.Newer != before.Newer {
		log.Info("newer image version", "patch", now.Patch, "minor", now.Minor, "major", now.Major)
	}
}
