package checkout

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestSilentServerIsGivenUpOn(t *testing.T) {
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release }))
	defer server.Close()
	defer close(release)

	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()

	if _, err := Tags(ctx, server.URL+"/project", ""); err == nil {
		t.Error("tags of a silent server")
	}
}
