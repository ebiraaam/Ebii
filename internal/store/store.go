package store

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/crypto/bcrypt"
	_ "modernc.org/sqlite"
)

var ErrNotFound = errors.New("record not found")

const (
	DefaultMaxConnections = 1
	MaxAllowedConnections = 1000
)

const (
	VPNProtocolRealityTCP = 1 << iota
	VPNProtocolRealityGRPC
	VPNProtocolsAll = VPNProtocolRealityTCP | VPNProtocolRealityGRPC
)

// Store owns the local SQLite database used by the self-hosted panel.
type Store struct {
	db *sql.DB
}

type User struct {
	ID             int64
	Username       string
	Label          string
	SSHEnabled     bool
	VPNEnabled     bool
	VPNProtocols   int
	VPNRealityTCP  bool
	VPNRealityGRPC bool
	QuotaGB        int64
	MaxConnections int
	ExpiresAt      *time.Time
	Suspended      bool
	CreatedAt      time.Time
}

type Session struct {
	TokenHash string
	CSRF      string
	ExpiresAt time.Time
}

func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := file.Close(); err != nil {
		return nil, err
	}
	if err := os.Chmod(path, 0o600); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	for _, pragma := range []string{"PRAGMA journal_mode=WAL", "PRAGMA foreign_keys=ON", "PRAGMA busy_timeout=5000"} {
		if _, err := db.Exec(pragma); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("sqlite setup: %w", err)
		}
	}
	if err := os.Chmod(path, 0o600); err != nil && !errors.Is(err, os.ErrNotExist) {
		_ = db.Close()
		return nil, err
	}
	if err := migrate(db); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := os.Chmod(path, 0o600); err != nil {
		_ = db.Close()
		return nil, err
	}
	return &Store{db: db}, nil
}

func (s *Store) Close() error { return s.db.Close() }

func migrate(db *sql.DB) error {
	_, err := db.Exec(`
CREATE TABLE IF NOT EXISTS settings (
  key TEXT PRIMARY KEY,
  value TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS sessions (
  token_hash TEXT PRIMARY KEY,
  csrf TEXT NOT NULL,
  expires_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS users (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  username TEXT NOT NULL UNIQUE,
  label TEXT NOT NULL,
	ssh_enabled INTEGER NOT NULL DEFAULT 0,
	vpn_enabled INTEGER NOT NULL DEFAULT 0,
	vpn_protocols INTEGER NOT NULL DEFAULT 1 CHECK(vpn_protocols BETWEEN 0 AND 3),
	quota_gb INTEGER NOT NULL DEFAULT 0,
	max_connections INTEGER NOT NULL DEFAULT 1 CHECK(max_connections BETWEEN 1 AND 1000),
	expires_at INTEGER,
  suspended INTEGER NOT NULL DEFAULT 0,
  created_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS users_created_at_idx ON users(created_at DESC);
`)
	if err != nil {
		return err
	}
	var hasMaxConnections int
	if err := db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('users') WHERE name='max_connections'`).Scan(&hasMaxConnections); err != nil {
		return fmt.Errorf("inspect users schema: %w", err)
	}
	if hasMaxConnections == 0 {
		if _, err := db.Exec(`ALTER TABLE users ADD COLUMN max_connections INTEGER NOT NULL DEFAULT 1 CHECK(max_connections BETWEEN 1 AND 1000)`); err != nil {
			return fmt.Errorf("add max_connections column: %w", err)
		}
	}
	var hasVPNProtocols int
	if err := db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('users') WHERE name='vpn_protocols'`).Scan(&hasVPNProtocols); err != nil {
		return fmt.Errorf("inspect VPN protocol schema: %w", err)
	}
	if hasVPNProtocols == 0 {
		if _, err := db.Exec(`ALTER TABLE users ADD COLUMN vpn_protocols INTEGER NOT NULL DEFAULT 1 CHECK(vpn_protocols BETWEEN 0 AND 3)`); err != nil {
			return fmt.Errorf("add vpn_protocols column: %w", err)
		}
	}
	if _, err := db.Exec(`UPDATE users SET vpn_protocols=0 WHERE vpn_enabled=0`); err != nil {
		return fmt.Errorf("normalize VPN protocol selections: %w", err)
	}
	return nil
}

func (s *Store) AdminExists() bool {
	var exists int
	err := s.db.QueryRow(`SELECT 1 FROM settings WHERE key='admin_hash'`).Scan(&exists)
	return err == nil
}

func (s *Store) CreateAdmin(username, password string) error {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec(`INSERT INTO settings(key,value) VALUES('admin_username',?)`, username); err != nil {
		return err
	}
	if _, err = tx.Exec(`INSERT INTO settings(key,value) VALUES('admin_hash',?)`, string(hash)); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) VerifyAdmin(username, password string) bool {
	var storedUser, hash string
	if err := s.db.QueryRow(`SELECT value FROM settings WHERE key='admin_username'`).Scan(&storedUser); err != nil || storedUser != username {
		return false
	}
	if err := s.db.QueryRow(`SELECT value FROM settings WHERE key='admin_hash'`).Scan(&hash); err != nil {
		return false
	}
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

func (s *Store) NewSession(session Session) error {
	_, _ = s.db.Exec(`DELETE FROM sessions WHERE expires_at <= ?`, time.Now().Unix())
	_, err := s.db.Exec(`INSERT INTO sessions(token_hash,csrf,expires_at) VALUES(?,?,?)`, session.TokenHash, session.CSRF, session.ExpiresAt.Unix())
	return err
}

func (s *Store) FindSession(hash string, now time.Time) (Session, error) {
	var session Session
	var expiry int64
	err := s.db.QueryRow(`SELECT token_hash,csrf,expires_at FROM sessions WHERE token_hash=?`, hash).Scan(&session.TokenHash, &session.CSRF, &expiry)
	if errors.Is(err, sql.ErrNoRows) {
		return Session{}, ErrNotFound
	}
	if err != nil {
		return Session{}, err
	}
	session.ExpiresAt = time.Unix(expiry, 0)
	if !session.ExpiresAt.After(now) {
		_, _ = s.db.Exec(`DELETE FROM sessions WHERE token_hash=?`, hash)
		return Session{}, ErrNotFound
	}
	return session, nil
}

func (s *Store) DeleteSession(hash string) error {
	_, err := s.db.Exec(`DELETE FROM sessions WHERE token_hash=?`, hash)
	return err
}

func (s *Store) CreateUser(u User) (int64, error) {
	if !u.VPNEnabled {
		u.VPNProtocols = 0
	} else if u.VPNProtocols == 0 {
		u.VPNProtocols = VPNProtocolRealityTCP
	}
	if u.VPNEnabled && (u.VPNProtocols < 1 || u.VPNProtocols&^VPNProtocolsAll != 0) {
		return 0, errors.New("at least one supported VPN protocol must be selected")
	}
	if u.MaxConnections == 0 {
		u.MaxConnections = DefaultMaxConnections
	}
	if u.MaxConnections < 1 || u.MaxConnections > MaxAllowedConnections {
		return 0, fmt.Errorf("max connections must be between 1 and %d", MaxAllowedConnections)
	}
	var expiry any
	if u.ExpiresAt != nil {
		expiry = u.ExpiresAt.Unix()
	}
	result, err := s.db.Exec(`INSERT INTO users(username,label,ssh_enabled,vpn_enabled,vpn_protocols,quota_gb,max_connections,expires_at,suspended,created_at) VALUES(?,?,?,?,?,?,?,?,?,?)`, u.Username, u.Label, boolInt(u.SSHEnabled), boolInt(u.VPNEnabled), u.VPNProtocols, u.QuotaGB, u.MaxConnections, expiry, boolInt(u.Suspended), time.Now().Unix())
	if err != nil {
		return 0, err
	}
	return result.LastInsertId()
}

func (s *Store) ListUsers() ([]User, error) {
	rows, err := s.db.Query(`SELECT id,username,label,ssh_enabled,vpn_enabled,vpn_protocols,quota_gb,max_connections,expires_at,suspended,created_at FROM users ORDER BY created_at DESC,id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	users := make([]User, 0)
	for rows.Next() {
		var u User
		var ssh, vpn, suspended int
		var vpnProtocols int
		var expiry sql.NullInt64
		var created int64
		if err := rows.Scan(&u.ID, &u.Username, &u.Label, &ssh, &vpn, &vpnProtocols, &u.QuotaGB, &u.MaxConnections, &expiry, &suspended, &created); err != nil {
			return nil, err
		}
		u.SSHEnabled, u.VPNEnabled, u.Suspended = ssh != 0, vpn != 0, suspended != 0
		u.VPNProtocols = vpnProtocols
		u.VPNRealityTCP = vpnProtocols&VPNProtocolRealityTCP != 0
		u.VPNRealityGRPC = vpnProtocols&VPNProtocolRealityGRPC != 0
		u.CreatedAt = time.Unix(created, 0)
		if expiry.Valid {
			t := time.Unix(expiry.Int64, 0)
			u.ExpiresAt = &t
		}
		users = append(users, u)
	}
	return users, rows.Err()
}

func (s *Store) SetSuspended(id int64, suspended bool) error {
	result, err := s.db.Exec(`UPDATE users SET suspended=? WHERE id=?`, boolInt(suspended), id)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) UpdateVPNProtocols(id int64, protocols int) error {
	if protocols < 1 || protocols&^VPNProtocolsAll != 0 {
		return errors.New("at least one supported VPN protocol must be selected")
	}
	result, err := s.db.Exec(`UPDATE users SET vpn_protocols=? WHERE id=? AND vpn_enabled=1`, protocols, id)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) UpdateMaxConnections(id int64, limit int) error {
	if limit < 1 || limit > MaxAllowedConnections {
		return fmt.Errorf("max connections must be between 1 and %d", MaxAllowedConnections)
	}
	result, err := s.db.Exec(`UPDATE users SET max_connections=? WHERE id=?`, limit, id)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) DeleteUser(id int64) error {
	result, err := s.db.Exec(`DELETE FROM users WHERE id=?`, id)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}
