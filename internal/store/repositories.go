package store

import (
	"database/sql"
	"errors"
	"net/url"
	"strings"
)

// Repository holds code whose dependencies are checked. The name identifies it, so it does not change.
type Repository struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

// Findings of a repository are kept like those of an app, as those of a server are.
const repositoryPrefix = "repo:"

// IsRepository tells the name of a repository from the one of an app.
func IsRepository(app string) bool {
	return strings.HasPrefix(app, repositoryPrefix)
}

// App is the name that the findings of the repository are saved under.
func (r Repository) App() string {
	return repositoryPrefix + r.Name
}

// Repositories sorted by name.
func (s Store) Repositories() ([]Repository, error) {
	rows, err := s.db.Query(`SELECT name, url FROM repositories ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	repositories := []Repository{}
	for rows.Next() {
		var repository Repository
		if err := rows.Scan(&repository.Name, &repository.URL); err != nil {
			return nil, err
		}
		repositories = append(repositories, repository)
	}

	return repositories, rows.Err()
}

// AddRepository fails when there is one of this name.
func (s Store) AddRepository(repository Repository) error {
	_, err := s.db.Exec(`INSERT INTO repositories VALUES (?, ?)`, repository.Name, repository.URL)
	return err
}

// RemoveRepository also forgets everything found in it.
func (s Store) RemoveRepository(name string) error {
	return s.inTransaction(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`DELETE FROM repositories WHERE name = ?`, name); err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM repository_updates WHERE repository = ?`, name); err != nil {
			return err
		}
		return removeApp(tx, Repository{Name: name}.App())
	})
}

// SetGitToken replaces the token of the address. Unlike the other secrets it is kept
// as it is, because it has to be sent to the server.
func (s Store) SetGitToken(address, token string) error {
	_, err := s.db.Exec(`INSERT OR REPLACE INTO git_tokens VALUES (?, ?)`, address, token)
	return err
}

// GitToken is the one whose address is the longest start of the repository's,
// empty when no address is.
func (s Store) GitToken(repositoryURL string) (string, error) {
	address, err := url.Parse(repositoryURL)
	if err != nil {
		return "", err
	}
	// Ends with "/", so github.com/me does not match github.com/meme.
	wanted := asPrefix(address.Host + address.Path)

	var token string
	err = s.db.QueryRow(`
		SELECT token FROM git_tokens
		WHERE instr(?, replace(address || '/', '.git/', '/')) = 1
		ORDER BY length(address) DESC LIMIT 1`, wanted).Scan(&token)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}

	return token, err
}

func asPrefix(address string) string {
	return strings.TrimSuffix(strings.ToLower(address), ".git") + "/"
}

// GitTokenAddresses are the addresses that have a token, sorted.
func (s Store) GitTokenAddresses() ([]string, error) {
	rows, err := s.db.Query(`SELECT address FROM git_tokens ORDER BY address`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	addresses := []string{}
	for rows.Next() {
		var address string
		if err := rows.Scan(&address); err != nil {
			return nil, err
		}
		addresses = append(addresses, address)
	}

	return addresses, rows.Err()
}

func (s Store) RemoveGitToken(address string) error {
	_, err := s.db.Exec(`DELETE FROM git_tokens WHERE address = ?`, address)
	return err
}
