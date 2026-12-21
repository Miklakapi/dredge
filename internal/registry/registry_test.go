package registry

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Miklakapi/dredge/internal/imageref"
)

func client(handler http.Handler) (Client, string) {
	server := httptest.NewServer(handler)
	host := strings.TrimPrefix(server.URL, "http://")

	return Client{http: server.Client(), scheme: "http"}, host
}

func TestTagsOverPagesAfterAnonymousToken(t *testing.T) {
	var host string
	mux := http.NewServeMux()
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("scope") != "repository:x/y:pull" {
			t.Errorf("scope = %q", r.URL.Query().Get("scope"))
		}
		fmt.Fprint(w, `{"token": "secret"}`)
	})
	mux.HandleFunc("/v2/x/y/tags/list", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer secret" {
			w.Header().Set("WWW-Authenticate", fmt.Sprintf(
				`Bearer realm="http://%s/token",service="test",scope="repository:x/y:pull"`, host))
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.Query().Get("last") == "" {
			w.Header().Set("Link", `</v2/x/y/tags/list?last=1.1&n=1000>; rel="next"`)
			fmt.Fprint(w, `{"tags": ["1.0", "1.1"]}`)
			return
		}
		fmt.Fprint(w, `{"tags": ["1.2"]}`)
	})
	c, address := client(mux)
	host = address

	tags, err := c.Tags(context.Background(), imageref.Ref{Registry: address, Repository: "x/y"})
	if err != nil || !slices.Equal(tags, []string{"1.0", "1.1", "1.2"}) {
		t.Errorf("tags = %v, %v", tags, err)
	}
}

func TestTokenOnlyOverTheSameScheme(t *testing.T) {
	c, address := client(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("WWW-Authenticate", `Bearer realm="https://token.example/token",service="x",scope="y"`)
		w.WriteHeader(http.StatusUnauthorized)
	}))

	if _, err := c.Tags(context.Background(), imageref.Ref{Registry: address, Repository: "x/y"}); err == nil {
		t.Error("a token was asked for over another scheme than the client uses")
	}
}

func TestNextPageOnlyOnTheSameHost(t *testing.T) {
	c, address := client(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Link", `<http://elsewhere.example/v2/x/y/tags/list?last=a>; rel="next"`)
		fmt.Fprint(w, `{"tags": ["a"]}`)
	}))

	if _, err := c.Tags(context.Background(), imageref.Ref{Registry: address, Repository: "x/y"}); err == nil {
		t.Error("the list went on at another host")
	}
}

func TestAnswerThatIsTooBig(t *testing.T) {
	c, address := client(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `{"tags": ["`+strings.Repeat("a", maxAnswer)+`"]}`)
	}))

	if _, err := c.Tags(context.Background(), imageref.Ref{Registry: address, Repository: "x/y"}); err == nil {
		t.Error("an answer over the limit was read")
	}
}

func TestRegistryThatRefuses(t *testing.T) {
	c, address := client(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))

	if _, err := c.Tags(context.Background(), imageref.Ref{Registry: address, Repository: "x/y"}); err == nil {
		t.Error("a missing repository is not an empty list")
	}
}

// bigRegistry never ends the list, unless it is asked for the tags after the current one.
func bigRegistry() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("last") == "1.0" {
			fmt.Fprint(w, `{"tags": ["1.1"]}`)
			return
		}
		w.Header().Set("Link", `</v2/x/y/tags/list?last=more&n=1000>; rel="next"`)
		fmt.Fprint(w, `{"tags": ["a"]}`)
	})
}

func TestRepositoryTooBigForARegistryInOrderOfTime(t *testing.T) {
	c, address := client(bigRegistry())
	c.chronological = []string{address}

	tags, err := c.Tags(context.Background(), imageref.Ref{Registry: address, Repository: "x/y", Tag: "1.0"})
	if err != nil || !slices.Equal(tags, []string{"1.1"}) {
		t.Errorf("tags = %v, %v", tags, err)
	}
}

func TestRepositoryTooBigForAnyOtherRegistry(t *testing.T) {
	c, address := client(bigRegistry())

	if _, err := c.Tags(context.Background(), imageref.Ref{Registry: address, Repository: "x/y", Tag: "1.0"}); err == nil {
		t.Error("a partial list is no answer")
	}
}

func TestRegistryThatAsksToWaitIsAskedAgain(t *testing.T) {
	refused := 0
	c, address := client(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if refused < 2 {
			refused++
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		fmt.Fprint(w, `{"tags": ["1.0"]}`)
	}))

	tags, err := c.Tags(context.Background(), imageref.Ref{Registry: address, Repository: "x/y"})
	if err != nil || !slices.Equal(tags, []string{"1.0"}) || refused != 2 {
		t.Errorf("tags = %v, refused %d times, %v", tags, refused, err)
	}
}

func TestRegistryThatNeverStopsAskingToWait(t *testing.T) {
	asked := 0
	c, address := client(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked++
		w.Header().Set("Retry-After", "0")
		w.WriteHeader(http.StatusTooManyRequests)
	}))

	if _, err := c.Tags(context.Background(), imageref.Ref{Registry: address, Repository: "x/y"}); err == nil || asked != maxRetries+1 {
		t.Errorf("asked %d times, %v", asked, err)
	}
}

func TestPauseIsNotLongerThanTheLongest(t *testing.T) {
	c := Client{longestPause: 30 * time.Second}
	response := func(retryAfter string) *http.Response {
		return &http.Response{Header: http.Header{"Retry-After": {retryAfter}}}
	}

	for retryAfter, want := range map[string]time.Duration{"2": 2 * time.Second, "3600": 30 * time.Second, "": defaultPause, "soon": defaultPause} {
		if got := c.pause(response(retryAfter)); got != want {
			t.Errorf("Retry-After %q: %s, want %s", retryAfter, got, want)
		}
	}
}

func TestSmallRepositoryInOrderOfTimeIsReadWhole(t *testing.T) {
	asked := 0
	c, address := client(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked++
		if r.URL.Query().Get("last") != "" {
			t.Error("a repository that fits a page was read from the current tag")
		}
		fmt.Fprint(w, `{"tags": ["0.9", "1.0", "1.1"]}`)
	}))
	c.chronological = []string{address}

	tags, err := c.Tags(context.Background(), imageref.Ref{Registry: address, Repository: "x/y", Tag: "1.0"})
	if err != nil || len(tags) != 3 || asked != 1 {
		t.Errorf("tags = %v, asked %d times, %v", tags, asked, err)
	}
}
