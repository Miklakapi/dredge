// Package docker reads what runs on the host from the Docker Engine API.
package docker

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"slices"
	"strings"
	"time"
)

type Container struct {
	App     string
	Name    string
	Image   string // As the app refers to it, e.g. caddy:2.10.
	ImageID string // Identifies the content, also when the tag moves.
}

// Image is scanned once, however many containers use it.
type Image struct {
	ID   string
	Name string
	Apps []string
}

// Details of an image that the list of containers does not carry.
type Details struct {
	Digest  string // What a registry calls this content. Empty for an image built on the host.
	Source  string // Where the project lives, as the image says.
	Version string // As the image says, which a tag does not always tell.
}

type Client struct {
	http *http.Client
}

func New(socket string) Client {
	var dialer net.Dialer

	return Client{http: &http.Client{
		Timeout: 30 * time.Second,
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				return dialer.DialContext(ctx, "unix", socket)
			},
		},
	}}
}

// RunningContainers are sorted by app and name.
func (c Client) RunningContainers() ([]Container, error) {
	var listed []struct {
		Names   []string
		Image   string
		ImageID string
		Labels  map[string]string
	}
	if err := c.get("/containers/json", &listed); err != nil {
		return nil, fmt.Errorf("docker: %w", err)
	}

	containers := make([]Container, 0, len(listed))
	for _, entry := range listed {
		name := strings.TrimPrefix(entry.Names[0], "/")
		containers = append(containers, Container{
			App:     appName(entry.Labels, name),
			Name:    name,
			Image:   entry.Image,
			ImageID: entry.ImageID,
		})
	}

	slices.SortFunc(containers, func(a, b Container) int {
		return cmp.Or(cmp.Compare(a.App, b.App), cmp.Compare(a.Name, b.Name))
	})

	return containers, nil
}

// Details of one image, found by its ID.
func (c Client) Details(id string) (Details, error) {
	var inspected struct {
		RepoDigests []string
		Config      struct{ Labels map[string]string }
	}
	if err := c.get("/images/"+id+"/json", &inspected); err != nil {
		return Details{}, fmt.Errorf("docker: %w", err)
	}

	labels := inspected.Config.Labels
	return Details{
		Digest:  firstDigest(inspected.RepoDigests),
		Source:  labels["org.opencontainers.image.source"],
		Version: labels["org.opencontainers.image.version"],
	}, nil
}

// An image has one digest per name it was pulled by, and they are the same content.
func firstDigest(repoDigests []string) string {
	if len(repoDigests) == 0 {
		return ""
	}

	_, digest, _ := strings.Cut(repoDigests[0], "@")
	return digest
}

// Images of the containers, in the order they appear.
func Images(containers []Container) []Image {
	var images []Image

	for _, c := range containers {
		i := slices.IndexFunc(images, func(image Image) bool { return image.ID == c.ImageID })
		if i < 0 {
			images = append(images, Image{ID: c.ImageID, Name: c.Image, Apps: []string{c.App}})
		} else if !slices.Contains(images[i].Apps, c.App) {
			images[i].Apps = append(images[i].Apps, c.App)
		}
	}

	return images
}

// TrueNAS runs every app as a Compose project named ix-<app>.
func appName(labels map[string]string, fallback string) string {
	return cmp.Or(strings.TrimPrefix(labels["com.docker.compose.project"], "ix-"), fallback)
}

func (c Client) get(path string, result any) error {
	// The host is ignored, every request goes to the socket.
	response, err := c.http.Get("http://docker" + path)
	if err != nil {
		return err
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected status: %s", response.Status)
	}

	return json.NewDecoder(response.Body).Decode(result)
}
