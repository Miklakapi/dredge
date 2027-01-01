package checkout

import (
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/go-git/go-git/v5/plumbing/transport/client"
	githttp "github.com/go-git/go-git/v5/plumbing/transport/http"
)

const token = "secret"

// origin is a repository on a git server over HTTPS which wants the token.
type origin struct {
	t    *testing.T
	url  string
	work string
}

func newOrigin(t *testing.T) origin {
	gitPath, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git is not installed")
	}

	root := t.TempDir()
	o := origin{t: t, work: filepath.Join(root, "project")}
	o.git("init", "--initial-branch=trunk", o.work)

	backend := &cgi.Handler{
		Path: gitPath,
		Args: []string{"http-backend"},
		Env:  []string{"GIT_PROJECT_ROOT=" + root, "GIT_HTTP_EXPORT_ALL=1"},
	}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, password, _ := r.BasicAuth(); password != token {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		backend.ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)

	before := client.Protocols["https"]
	client.InstallProtocol("https", githttp.NewClient(server.Client()))
	t.Cleanup(func() { client.InstallProtocol("https", before) })

	o.url = server.URL + "/project/.git"
	return o
}

func (o origin) git(args ...string) {
	cmd := exec.Command("git", args...)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_AUTHOR_NAME=a", "GIT_AUTHOR_EMAIL=a@b", "GIT_COMMITTER_NAME=a", "GIT_COMMITTER_EMAIL=a@b")
	if output, err := cmd.CombinedOutput(); err != nil {
		o.t.Fatalf("git %v: %v: %s", args, err, output)
	}
}

func (o origin) commit(file, content string) {
	if err := os.WriteFile(filepath.Join(o.work, file), []byte(content), 0o600); err != nil {
		o.t.Fatal(err)
	}
	o.git("-C", o.work, "add", "-A")
	o.git("-C", o.work, "commit", "-m", content)
}

func check(t *testing.T, dir, file, want string) {
	t.Helper()

	content, err := os.ReadFile(filepath.Join(dir, file))
	if err != nil || string(content) != want {
		t.Errorf("%s = %q, error = %v, want %q", file, content, err, want)
	}
}

func TestCopyFollowsTheDefaultBranch(t *testing.T) {
	o := newOrigin(t)
	dir := filepath.Join(t.TempDir(), "copy")
	update := func() {
		t.Helper()
		if err := update(t.Context(), o.url, token, dir); err != nil {
			t.Fatal(err)
		}
	}

	o.commit("go.mod", "first")
	update()
	check(t, dir, "go.mod", "first")

	// Nothing moved.
	update()

	for _, content := range []string{"second", "third", "fourth"} {
		o.commit("go.mod", content)
		update()
		check(t, dir, "go.mod", content)
	}

	o.git("-C", o.work, "rm", "go.mod")
	o.commit("composer.json", "fifth")
	o.commit("composer.json", "sixth")
	update()
	check(t, dir, "composer.json", "sixth")
	if _, err := os.Stat(filepath.Join(dir, "go.mod")); !os.IsNotExist(err) {
		t.Errorf("a removed file stayed: %v", err)
	}

	// History rewritten, as after an amended commit.
	o.git("-C", o.work, "commit", "--amend", "-m", "rewritten")
	o.git("-C", o.work, "reset", "--hard", "HEAD~2")
	o.commit("composer.json", "rewritten")
	update()
	check(t, dir, "composer.json", "rewritten")
}

func TestInterruptedCopyIsDownloadedAgain(t *testing.T) {
	o := newOrigin(t)
	dir := filepath.Join(t.TempDir(), "copy")
	o.commit("go.mod", "first")
	if err := update(t.Context(), o.url, token, dir); err != nil {
		t.Fatal(err)
	}

	// HEAD is already on the newest commit, the file is not written yet.
	if err := os.Remove(marker(dir)); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("half"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := update(t.Context(), o.url, token, dir); err != nil {
		t.Fatal(err)
	}
	check(t, dir, "go.mod", "first")
}

func TestPrivateRepositoryNeedsTheToken(t *testing.T) {
	o := newOrigin(t)
	o.commit("go.mod", "first")

	if err := update(t.Context(), o.url, "", filepath.Join(t.TempDir(), "copy")); err == nil {
		t.Error("downloaded without a token")
	}
}

func TestCopyOfAnotherRepositoryIsReplaced(t *testing.T) {
	first, second := newOrigin(t), newOrigin(t)
	first.commit("go.mod", "first")
	second.commit("go.mod", "second")
	copies := Copies{Dir: t.TempDir()}

	var dir string
	for _, o := range []origin{first, second} {
		// Each server has its own certificate, the last one is trusted.
		var err error
		if dir, err = copies.Update(t.Context(), "tool", o.url, token); err != nil {
			t.Log(err)
		}
	}
	check(t, dir, "go.mod", "second")

	if err := copies.KeepOnly([]string{"other"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("the copy stayed: %v", err)
	}
}

func TestTags(t *testing.T) {
	o := newOrigin(t)
	o.commit("go.mod", "first")
	o.git("-C", o.work, "tag", "v1.0.0")

	tags, err := Tags(t.Context(), o.url, token)
	if err != nil || !slices.Equal(tags, []string{"v1.0.0"}) {
		t.Errorf("tags = %v, error = %v", tags, err)
	}
}
