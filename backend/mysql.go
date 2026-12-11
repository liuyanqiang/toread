package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
)

type store struct {
	tx   *sql.Tx
	data *state
}

func secret(name string) (string, error) {
	if path := os.Getenv(name + "_FILE"); path != "" {
		b, err := os.ReadFile(path)
		return strings.TrimRight(string(b), "\r\n"), err
	}
	return os.Getenv(name), nil
}

func openDatabase() (*sql.DB, error) {
	cfg := mysql.NewConfig()
	cfg.User = os.Getenv("MYSQL_USER")
	cfg.DBName = os.Getenv("MYSQL_DATABASE")
	host := os.Getenv("MYSQL_HOST")
	if cfg.User == "" || cfg.DBName == "" || host == "" {
		return nil, errors.New("MYSQL_HOST, MYSQL_USER and MYSQL_DATABASE required")
	}
	var err error
	cfg.Passwd, err = secret("MYSQL_PASSWORD")
	if err != nil {
		return nil, err
	}
	port := os.Getenv("MYSQL_PORT")
	if port == "" {
		port = "3306"
	}
	cfg.Net = "tcp"
	cfg.Addr = net.JoinHostPort(host, port)
	cfg.TLSConfig = os.Getenv("MYSQL_TLS")
	if cfg.TLSConfig != "" && cfg.TLSConfig != "true" {
		return nil, errors.New("MYSQL_TLS must be true or empty (private network)")
	}
	cfg.Timeout = 5 * time.Second
	cfg.ReadTimeout = 15 * time.Second
	cfg.WriteTimeout = 15 * time.Second
	driver, err := mysql.NewConnector(cfg)
	if err != nil {
		return nil, err
	}
	db := sql.OpenDB(driver)
	db.SetMaxOpenConns(12)
	db.SetMaxIdleConns(4)
	db.SetConnMaxLifetime(3 * time.Minute)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := initialize(ctx, db); err != nil {
		db.Close()
		return nil, fmt.Errorf("initialize MySQL: %w", err)
	}
	return db, nil
}

func initialize(ctx context.Context, db *sql.DB) error {
	for _, ddl := range []string{
		"CREATE TABLE IF NOT EXISTS console_config (id TINYINT PRIMARY KEY, data JSON NOT NULL) ENGINE=InnoDB",
		"CREATE TABLE IF NOT EXISTS console_audit (seq BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY, entry JSON NOT NULL) ENGINE=InnoDB",
		"CREATE TABLE IF NOT EXISTS console_session (token_hash BINARY(32) PRIMARY KEY, user_id VARCHAR(64) NOT NULL, expires_at DATETIME NOT NULL, INDEX(user_id), INDEX(expires_at)) ENGINE=InnoDB",
	} {
		if _, err := db.ExecContext(ctx, ddl); err != nil {
			return err
		}
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// A sentinel only exists inside the initializing transaction. Concurrent starts wait here.
	if _, err = tx.Exec("INSERT INTO console_config(id,data) VALUES (1,JSON_OBJECT()) ON DUPLICATE KEY UPDATE id=id"); err != nil {
		return err
	}
	var empty bool
	if err = tx.QueryRow("SELECT JSON_LENGTH(data)=0 FROM console_config WHERE id=1 FOR UPDATE").Scan(&empty); err != nil {
		return err
	}
	if empty {
		initial, err := seedState()
		if err != nil {
			return err
		}
		value, err := json.Marshal(initial)
		if err != nil {
			return err
		}
		if _, err = tx.Exec("UPDATE console_config SET data=? WHERE id=1", value); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (app *application) handle(r *http.Request, input map[string]any) (response, error) {
	if r.URL.Path == "/api/login" && r.Method == http.MethodPost && !app.limiter.allow(input) {
		return response{}, &apiError{http.StatusTooManyRequests, "登录尝试过多，请稍后再试"}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	readOnly := r.Method == http.MethodGet
	tx, err := app.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: readOnly})
	if err != nil {
		return response{}, err
	}
	defer tx.Rollback()
	query := "SELECT data FROM console_config WHERE id=1"
	if !readOnly {
		query += " FOR UPDATE"
	}
	var raw []byte
	if err = tx.QueryRow(query).Scan(&raw); err != nil {
		return response{}, err
	}
	var data state
	if err = json.Unmarshal(raw, &data); err != nil {
		return response{}, err
	}
	requestApp := *app
	requestApp.store = &store{tx: tx, data: &data}
	reply, err := requestApp.route(r, input)
	if err != nil {
		return response{}, err
	}
	if err = tx.Commit(); err != nil {
		return response{}, err
	}
	return reply, nil
}

func (s *store) transact(update func(*state) error) error {
	if err := update(s.data); err != nil {
		return err
	}
	for _, entry := range s.data.Audit {
		value, err := json.Marshal(entry)
		if err != nil {
			return err
		}
		if _, err = s.tx.Exec("INSERT INTO console_audit(entry) VALUES(?)", value); err != nil {
			return err
		}
	}
	s.data.Audit = nil
	value, err := json.Marshal(s.data)
	if err != nil {
		return err
	}
	_, err = s.tx.Exec("UPDATE console_config SET data=? WHERE id=1", value)
	return err
}

func (s *store) audit(limit int) ([]auditEntry, error) {
	rows, err := s.tx.Query("SELECT entry FROM console_audit ORDER BY seq DESC LIMIT ?", limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	entries := []auditEntry{}
	for rows.Next() {
		var raw []byte
		var entry auditEntry
		if err = rows.Scan(&raw); err != nil {
			return nil, err
		}
		if err = json.Unmarshal(raw, &entry); err != nil {
			return nil, err
		}
		entries = append(entries, entry)
	}
	return entries, rows.Err()
}
