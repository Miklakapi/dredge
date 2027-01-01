package web

import (
	"net/http"
	"strings"
	"testing"
)

func TestRepositories(t *testing.T) {
	h, _ := handler(t)
	access, _ := logIn(t, h)
	call := func(method, path, body string) int {
		return request(h, method, path, body, access).Code
	}

	if code := request(h, http.MethodGet, "/api/repositories", "").Code; code != http.StatusUnauthorized {
		t.Errorf("without a login: %d", code)
	}

	steps := []struct {
		body string
		want int
	}{
		{`{"url": "https://github.com/me/Lumen.git/"}`, 204},
		{`{"url": "https://github.com/me/lumen"}`, 409},
		{`{"url": "https://git.home/other/lumen"}`, 409},
		{`{"url": "https://git.home/other/lumen", "name": "lumen-fork"}`, 204},
		{`{"url": "git@github.com:me/tool.git"}`, 400},
		{`{"url": "http://github.com/me/tool"}`, 400},
		{`{"url": "https://token@github.com/me/tool"}`, 400},
		{`{"url": "https://github.com"}`, 400},
		{`{"url": "https://github.com/me/tool", "name": "My Tool"}`, 400},
	}
	for _, step := range steps {
		if code := call("POST", "/api/repositories", step.body); code != step.want {
			t.Errorf("%s: %d, want %d", step.body, code, step.want)
		}
	}

	if code := call("DELETE", "/api/repositories/lumen-fork", ""); code != 204 {
		t.Errorf("removal: %d", code)
	}
	list := request(h, http.MethodGet, "/api/repositories", "", access).Body.String()
	if want := `[{"name":"lumen","url":"https://github.com/me/Lumen.git"}]`; strings.TrimSpace(list) != want {
		t.Errorf("list = %s", list)
	}
}

func TestGitTokens(t *testing.T) {
	h, _ := handler(t)
	access, _ := logIn(t, h)
	call := func(method, path, body string) int {
		return request(h, method, path, body, access).Code
	}
	list := func() string {
		return strings.TrimSpace(request(h, http.MethodGet, "/api/git-tokens", "", access).Body.String())
	}

	steps := []struct {
		body string
		want int
	}{
		{`{"address": "https://GitHub.com/Me/", "token": "secret"}`, 204},
		{`{"address": "git.home:3000", "token": "secret"}`, 204},
		{`{"address": "http://git.home", "token": "secret"}`, 400},
		{`{"address": "github.com", "token": " "}`, 400},
		{`{"address": "", "token": "secret"}`, 400},
	}
	for _, step := range steps {
		if code := call("POST", "/api/git-tokens", step.body); code != step.want {
			t.Errorf("%s: %d, want %d", step.body, code, step.want)
		}
	}

	if got, want := list(), `["git.home:3000","github.com/me"]`; got != want {
		t.Errorf("list = %s, want %s", got, want)
	}
	if code := call("DELETE", "/api/git-tokens/github.com%2Fme", ""); code != 204 {
		t.Errorf("removal: %d", code)
	}
	if got, want := list(), `["git.home:3000"]`; got != want {
		t.Errorf("after removal: %s, want %s", got, want)
	}
}

func TestUnscannedRepositoryIsNotClean(t *testing.T) {
	h, _ := handler(t)
	access, _ := logIn(t, h)
	request(h, http.MethodPost, "/api/repositories", `{"url": "https://github.com/me/lumen"}`, access)

	export := request(h, http.MethodGet, "/api/export.csv", "", access).Body.String()
	if !strings.Contains(export, "repo:lumen,") || !strings.Contains(export, "not scanned") {
		t.Errorf("export = %s", export)
	}
	page := request(h, http.MethodGet, "/api/findings", "", access).Body.String()
	if want := `"repositories":[{"app":"repo:lumen","url":"https://github.com/me/lumen"}]`; !strings.Contains(page, want) {
		t.Errorf("page = %s", page)
	}
	if code := request(h, http.MethodPost, "/api/repositories/lumen/scan", "", access).Code; code != http.StatusAccepted {
		t.Errorf("scan: %d", code)
	}
	if code := request(h, http.MethodPost, "/api/repositories/lumen/check-updates", "", access).Code; code != http.StatusAccepted {
		t.Errorf("check for updates: %d", code)
	}
}
