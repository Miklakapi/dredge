package store

import (
	"slices"
	"testing"
)

func TestRepositories(t *testing.T) {
	db := open(t)
	lumen := Repository{Name: "lumen", URL: "https://github.com/me/lumen"}

	if err := db.AddRepository(lumen); err != nil {
		t.Fatal(err)
	}
	if db.AddRepository(lumen) == nil {
		t.Error("a second repository of the same name was added")
	}

	list, err := db.Repositories()
	if err != nil || !slices.Equal(list, []Repository{lumen}) {
		t.Errorf("repositories = %+v, error = %v", list, err)
	}

	if err := db.RemoveRepository(lumen.Name); err != nil {
		t.Fatal(err)
	}
	if list, err := db.Repositories(); err != nil || len(list) != 0 {
		t.Errorf("after removal: %+v, error = %v", list, err)
	}
}

func TestGitTokenOfAnAddressIsReplaced(t *testing.T) {
	db := open(t)

	for _, token := range []string{"old", "new"} {
		if err := db.SetGitToken("github.com", token); err != nil {
			t.Fatal(err)
		}
	}

	addresses, err := db.GitTokenAddresses()
	if err != nil || !slices.Equal(addresses, []string{"github.com"}) {
		t.Errorf("addresses = %v, error = %v", addresses, err)
	}
}

func TestGitTokenOfTheLongestAddressWins(t *testing.T) {
	db := open(t)

	for address, token := range map[string]string{"github.com": "all", "github.com/me": "mine", "github.com/me/tool.git": "tool"} {
		if err := db.SetGitToken(address, token); err != nil {
			t.Fatal(err)
		}
	}

	for url, want := range map[string]string{
		"https://github.com/other/lib":     "all",
		"https://GitHub.com/Me/lumen":      "mine",
		"https://github.com/meme/lib":      "all",
		"https://github.com/me/tool":       "tool",
		"https://github.com/me/tool.git":   "tool",
		"https://github.com.evil/me/lumen": "",
		"https://git.home/me/lumen":        "",
	} {
		if got, err := db.GitToken(url); err != nil || got != want {
			t.Errorf("%s: %q, error = %v, want %q", url, got, err, want)
		}
	}
}
