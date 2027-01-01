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
