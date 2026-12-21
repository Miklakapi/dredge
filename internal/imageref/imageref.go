// Package imageref splits an image reference such as ghcr.io/x/y:1.2 into its parts.
package imageref

import (
	"errors"
	"strings"
)

const (
	hub         = "docker.io"
	officialHub = "library/"
	defaultTag  = "latest"
)

type Ref struct {
	Registry   string // docker.io when the reference names none.
	Repository string // Official Docker Hub images have the library/ prefix.
	Tag        string // latest when the reference names neither a tag nor a digest.
	Digest     string // Empty when the reference is not pinned.
}

var ErrInvalid = errors.New("invalid image reference")

func Parse(reference string) (Ref, error) {
	rest, digest, _ := strings.Cut(reference, "@")
	registry, rest := splitRegistry(rest)
	repository, tag := splitTag(rest)

	if repository == "" || strings.HasPrefix(reference, "sha256:") {
		return Ref{}, ErrInvalid
	}
	if registry == hub && !strings.Contains(repository, "/") {
		repository = officialHub + repository
	}
	if tag == "" && digest == "" {
		tag = defaultTag
	}

	return Ref{Registry: registry, Repository: repository, Tag: tag, Digest: digest}, nil
}

// The first part is a registry only when it looks like a host, as Docker decides it.
func splitRegistry(reference string) (registry, rest string) {
	host, rest, found := strings.Cut(reference, "/")
	if !found || !isHost(host) {
		return hub, reference
	}

	return host, rest
}

func isHost(part string) bool {
	return strings.ContainsAny(part, ".:") || part == "localhost"
}

func splitTag(reference string) (repository, tag string) {
	repository, tag, _ = strings.Cut(reference, ":")
	return repository, tag
}
