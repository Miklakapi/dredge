package store

// MCPToken is what is shown of a token. The token itself cannot be read back.
type MCPToken struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

func (s Store) AddMCPToken(name string, hash []byte) error {
	_, err := s.db.Exec(`INSERT INTO mcp_tokens (name, hash) VALUES (?, ?)`, name, hash)
	return err
}

// MCPTokens are all of them, the newest first.
func (s Store) MCPTokens() ([]MCPToken, error) {
	rows, err := s.db.Query(`SELECT id, name FROM mcp_tokens ORDER BY id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	tokens := []MCPToken{}
	for rows.Next() {
		var token MCPToken
		if err := rows.Scan(&token.ID, &token.Name); err != nil {
			return nil, err
		}
		tokens = append(tokens, token)
	}

	return tokens, rows.Err()
}

func (s Store) RemoveMCPToken(id int64) error {
	_, err := s.db.Exec(`DELETE FROM mcp_tokens WHERE id = ?`, id)
	return err
}

// MCPTokenKnown tells whether there is this token.
func (s Store) MCPTokenKnown(hash []byte) (bool, error) {
	var known bool
	err := s.db.QueryRow(`SELECT EXISTS (SELECT 1 FROM mcp_tokens WHERE hash = ?)`, hash).Scan(&known)
	return known, err
}
