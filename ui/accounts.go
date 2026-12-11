package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"strings"

	"golang.org/x/crypto/bcrypt"
	_ "modernc.org/sqlite"
)

const (
	roleAdmin       = "admin"
	roleOperator    = "operator"
	accountActive   = "active"
	accountPending  = "pending"
	accountDisabled = "disabled"
)

var accountName = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{2,63}$`)

type account struct {
	Username string `json:"username"`
	Role     string `json:"role"`
	Status   string `json:"status"`
	hash     []byte
}

func openAccounts(path, admin, passwordFile string, legacy map[string][]byte) (*sql.DB, []byte, error) {
	if !accountName.MatchString(admin) {
		return nil, nil, errors.New("invalid bootstrap admin username")
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, nil, err
	}
	if err = file.Close(); err != nil {
		return nil, nil, err
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, nil, err
	}
	db.SetMaxOpenConns(1)
	hash, err := initializeAccounts(db, admin, passwordFile, legacy)
	if err != nil {
		_ = db.Close()
		return nil, nil, err
	}
	return db, hash, nil
}

func initializeAccounts(db *sql.DB, admin, passwordFile string, legacy map[string][]byte) ([]byte, error) {
	if _, err := db.Exec(`PRAGMA busy_timeout = 5000;
		CREATE TABLE IF NOT EXISTS accounts (
			username TEXT PRIMARY KEY,
			password_hash BLOB NOT NULL,
			role TEXT NOT NULL CHECK (role IN ('admin', 'operator')),
			status TEXT NOT NULL CHECK (status IN ('active', 'pending', 'disabled'))
		);
		CREATE TABLE IF NOT EXISTS automation_tokens (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			digest BLOB NOT NULL UNIQUE,
			expires INTEGER NOT NULL
		);
		CREATE TABLE IF NOT EXISTS automation_quotas (
 token_id TEXT PRIMARY KEY,
 quota INTEGER NOT NULL CHECK (quota BETWEEN 0 AND 1000)
 );
 CREATE TABLE IF NOT EXISTS automation_sessions (
			id TEXT PRIMARY KEY,
			token_id TEXT NOT NULL,
			created INTEGER NOT NULL
		);
		CREATE INDEX IF NOT EXISTS automation_sessions_token ON automation_sessions(token_id)`); err != nil {
		return nil, err
	}
	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var count int
	if err := tx.QueryRow("SELECT count(*) FROM accounts").Scan(&count); err != nil {
		return nil, err
	}
	if count == 0 {
		adminHash := legacy[admin]
		if len(adminHash) == 0 {
			if passwordFile == "" {
				return nil, errors.New("an admin password file is required for an empty accounts database")
			}
			password, err := os.ReadFile(passwordFile)
			if err != nil {
				return nil, err
			}
			adminHash, err = accountPasswordHash(strings.TrimRight(string(password), "\r\n"))
			if err != nil {
				return nil, err
			}
		}
		if _, err := tx.Exec("INSERT INTO accounts VALUES (?, ?, ?, ?)", admin, adminHash, roleAdmin, accountActive); err != nil {
			return nil, err
		}
		for name, hash := range legacy {
			if name == admin {
				continue
			}
			if !accountName.MatchString(name) {
				return nil, fmt.Errorf("invalid username in migration: %q", name)
			}
			if _, err := tx.Exec("INSERT INTO accounts VALUES (?, ?, ?, ?)", name, hash, roleOperator, accountActive); err != nil {
				return nil, err
			}
		}
	}
	var dummy []byte
	if err := tx.QueryRow("SELECT password_hash FROM accounts WHERE role = ? AND status = ? LIMIT 1", roleAdmin, accountActive).Scan(&dummy); err != nil {
		return nil, err
	}
	return dummy, tx.Commit()
}

func accountPasswordHash(password string) ([]byte, error) {
	if len(password) < 12 || len(password) > 72 {
		return nil, errors.New("Use a password between 12 and 72 bytes.")
	}
	return bcrypt.GenerateFromPassword([]byte(password), 12)
}

func (g *loginGate) account(ctx context.Context, username string) (account, error) {
	if g.db == nil {
		hash, found := g.users[username]
		if !found {
			return account{}, sql.ErrNoRows
		}
		return account{Username: username, Role: roleOperator, Status: accountActive, hash: hash}, nil
	}
	item := account{Username: username}
	err := g.db.QueryRowContext(ctx, "SELECT role, status, password_hash FROM accounts WHERE username = ?", username).
		Scan(&item.Role, &item.Status, &item.hash)
	return item, err
}

func (g *loginGate) signup(w http.ResponseWriter, r *http.Request) {
	if !g.signupEnabled {
		http.NotFound(w, r)
		return
	}
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		renderAccountPage(w, http.StatusOK, true, false, "")
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "GET, HEAD, POST")
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	if err := r.ParseForm(); err != nil {
		renderAccountPage(w, http.StatusBadRequest, true, false, "The signup request was invalid.")
		return
	}
	name, password := r.PostForm.Get("username"), r.PostForm.Get("password")
	if !accountName.MatchString(name) {
		renderAccountPage(w, http.StatusBadRequest, true, false, "Use 3–64 lowercase letters, digits, dots, hyphens or underscores.")
		return
	}
	g.mu.Lock()
	allowed, retry := g.signupRate.take(8)
	g.mu.Unlock()
	if !allowed {
		w.Header().Set("Retry-After", fmt.Sprint(retry))
		renderAccountPage(w, http.StatusTooManyRequests, true, false, "Too many signup requests. Try again shortly.")
		return
	}
	hash, err := accountPasswordHash(password)
	if err != nil {
		renderAccountPage(w, http.StatusBadRequest, true, false, err.Error())
		return
	}
	_, err = g.db.ExecContext(r.Context(), `INSERT OR IGNORE INTO accounts
		SELECT ?, ?, ?, ? WHERE (SELECT count(*) FROM accounts) < 256`,
		name, hash, roleOperator, accountPending)
	if err != nil {
		http.Error(w, "Signup temporarily unavailable", http.StatusServiceUnavailable)
		return
	}
	renderAccountPage(w, http.StatusOK, true, false, "If that username is available, your request has been sent for admin approval.")
}
