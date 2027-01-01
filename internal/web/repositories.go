package web

import (
	"cmp"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/Miklakapi/dredge/internal/store"
)

// The name ends up in addresses of the page and in log lines.
var repositoryName = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,62}$`)

func (s server) repositories(w http.ResponseWriter, _ *http.Request) {
	repositories, err := s.store.Repositories()
	if err != nil {
		fail(w, "cannot read the repositories", err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	// It fails only when the browser is gone.
	_ = json.NewEncoder(w).Encode(repositories)
}

// addRepository names it after the end of its address, unless a name was given.
func (s server) addRepository(w http.ResponseWriter, r *http.Request) {
	var request store.Repository
	if !decode(w, r, &request) {
		return
	}

	address, valid := parseHTTPS(request.URL)
	if !valid || address.Path == "" {
		http.Error(w, "an address is like https://github.com/owner/project", http.StatusBadRequest)
		return
	}
	repository := store.Repository{
		Name: cmp.Or(request.Name, strings.ToLower(path.Base(withoutGit(address.Path)))),
		URL:  address.String(),
	}
	if !repositoryName.MatchString(repository.Name) {
		http.Error(w, "a name has lowercase letters, digits, ., - and _", http.StatusBadRequest)
		return
	}

	others, err := s.store.Repositories()
	if err != nil {
		fail(w, "repository not added", err)
		return
	}
	if slices.ContainsFunc(others, func(other store.Repository) bool { return other.Name == repository.Name }) {
		http.Error(w, "there is a repository of this name, give it another one", http.StatusConflict)
		return
	}
	// One repository twice would show every finding twice.
	if slices.ContainsFunc(others, func(other store.Repository) bool {
		return strings.EqualFold(withoutGit(other.URL), withoutGit(repository.URL))
	}) {
		http.Error(w, "this repository is on the list already", http.StatusConflict)
		return
	}

	if err := s.store.AddRepository(repository); err != nil {
		fail(w, "repository not added", err)
		return
	}
	slog.Info("repository added", "repository", repository.Name, "address", repository.URL)

	w.WriteHeader(http.StatusNoContent)
}

func (s server) removeRepository(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if err := s.store.RemoveRepository(name); err != nil {
		fail(w, "repository not removed", err)
		return
	}
	slog.Info("repository removed", "repository", name)

	w.WriteHeader(http.StatusNoContent)
}

// The tokens themselves never leave dredge this way.
func (s server) gitTokens(w http.ResponseWriter, _ *http.Request) {
	addresses, err := s.store.GitTokenAddresses()
	if err != nil {
		fail(w, "cannot read the tokens", err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(addresses)
}

// setGitToken takes the address of a host, or of a part of it like github.com/owner.
func (s server) setGitToken(w http.ResponseWriter, r *http.Request) {
	var request struct{ Address, Token string }
	if !decode(w, r, &request) {
		return
	}

	given := strings.TrimSpace(request.Address)
	if !strings.Contains(given, "://") {
		given = "https://" + given
	}
	address, valid := parseHTTPS(given)
	token := strings.TrimSpace(request.Token)
	if !valid || token == "" {
		http.Error(w, "an address like github.com or github.com/owner and a token are required", http.StatusBadRequest)
		return
	}
	prefix := strings.ToLower(address.Host + address.Path)

	if err := s.store.SetGitToken(prefix, token); err != nil {
		fail(w, "token not saved", err)
		return
	}
	slog.Info("git token saved", "address", prefix)

	w.WriteHeader(http.StatusNoContent)
}

func (s server) removeGitToken(w http.ResponseWriter, r *http.Request) {
	address := r.PathValue("address")
	if err := s.store.RemoveGitToken(address); err != nil {
		fail(w, "token not removed", err)
		return
	}
	slog.Info("git token removed", "address", address)

	w.WriteHeader(http.StatusNoContent)
}

// parseHTTPS refuses credentials in the address, as it is shown and logged.
func parseHTTPS(given string) (*url.URL, bool) {
	address, err := url.Parse(strings.TrimRight(strings.TrimSpace(given), "/"))
	valid := err == nil && address.Scheme == "https" && address.Host != "" &&
		address.User == nil && address.RawQuery == "" && address.Fragment == ""

	return address, valid
}

// The same repository answers with and without it.
func withoutGit(address string) string {
	return strings.TrimSuffix(address, ".git")
}
