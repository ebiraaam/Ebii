package store

import "database/sql"

func (s *Store) AdminName() (string, error) {
	var name string
	err := s.db.QueryRow(`SELECT value FROM settings WHERE key='admin_username'`).Scan(&name)
	if err == sql.ErrNoRows {
		return "", ErrNotFound
	}
	return name, err
}
