package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"os"
	"reflect"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
)

// The API is the only consumer of this file. Never pass the connection string to Vite.
func readMySQLConfig(path string) (*mysql.Config, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	values := make(map[string]string)
	for i, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			return nil, fmt.Errorf("invalid MySQL config on line %d", i+1)
		}
		values[strings.TrimSpace(k)] = strings.TrimSpace(v)
	}
	cfg := mysql.NewConfig()
	cfg.User, cfg.Passwd, cfg.DBName = values["MYSQL_USER"], values["MYSQL_PASSWORD"], values["MYSQL_DATABASE"]
	if cfg.User == "" || cfg.DBName == "" {
		return nil, errors.New("MYSQL_USER and MYSQL_DATABASE are required")
	}
	if socket := values["MYSQL_SOCKET"]; socket != "" {
		cfg.Net, cfg.Addr = "unix", socket
	} else {
		host, port := values["MYSQL_HOST"], values["MYSQL_PORT"]
		if host == "" {
			host = "127.0.0.1"
		}
		if port == "" {
			port = "3306"
		}
		cfg.Net, cfg.Addr = "tcp", net.JoinHostPort(host, port)
	}
	cfg.ParseTime = true
	cfg.Loc = time.UTC
	cfg.Timeout, cfg.ReadTimeout, cfg.WriteTimeout = 4*time.Second, 10*time.Second, 10*time.Second
	return cfg, nil
}

func openConfiguredStore(initialize bool, schema string) (*store, error) {
	path := os.Getenv("ADMIN_DB_CONFIG")
	if path == "" {
		path = "backend/.env.local"
	}
	cfg, err := readMySQLConfig(path)

	if err != nil {
		return nil, err
	}
	connector, err := mysql.NewConnector(cfg)
	if err != nil {
		return nil, err
	}
	db := sql.OpenDB(connector)
	db.SetMaxOpenConns(4)
	db.SetConnMaxLifetime(5 * time.Minute)
	s := &store{db: db}
	s.save = s.saveMySQL
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if initialize {
		err = s.initMySQL(ctx, schema)
	}
	if err == nil {
		err = s.reloadMySQL(ctx)
	}
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("MySQL storage (run make db-init for a new database): %w", err)
	}
	return s, nil
}

// DDL is idempotent. The initial data and the singleton revision are committed together.
func (s *store) initMySQL(ctx context.Context, schema string) error {
	ddl, err := os.ReadFile(schema)
	if err != nil {
		return err
	}
	for _, stmt := range strings.Split(string(ddl), ";") {
		if strings.TrimSpace(stmt) == "" {
			continue
		}
		if _, err := s.db.ExecContext(ctx, stmt); err != nil {
			return err
		}
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var revision uint64
	err = tx.QueryRowContext(ctx, "SELECT revision FROM admin_store WHERE id=1 FOR UPDATE").Scan(&revision)
	if err == nil {
		return nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	// Refuse to mix seed rows into any installation with pre-existing application data.
	for _, table := range []string{"admin_user", "admin_role", "admin_module", "admin_menu", "admin_permission", "admin_audit_log", "admin_dictionary", "admin_project"} {
		var occupied bool
		if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM "+table+")").Scan(&occupied); err != nil {
			return err
		}
		if occupied {
			return fmt.Errorf("%s has existing data but no import marker, initialization stopped", table)
		}
	}
	password := os.Getenv("ADMIN_INITIAL_PASSWORD")
	if password == "" || jsStringLength(password) > 128 {
		return errors.New("set ADMIN_INITIAL_PASSWORD for first initialization (1 to 128 characters)")
	}
	initial, err := seedState(password)
	if err != nil {
		return err
	}
	if err := saveChanges(ctx, tx, &state{}, initial); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO admin_store (id,revision) VALUES (1,1)"); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *store) reloadMySQL(ctx context.Context) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var revision uint64
	if err := tx.QueryRowContext(ctx, "SELECT revision FROM admin_store WHERE id=1").Scan(&revision); err != nil {
		return err
	}
	data := &state{}
	if err := loadIAM(ctx, tx, data); err != nil {
		return err
	}
	if err := loadDirectory(ctx, tx, data); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.data, s.revision = data, revision
	return nil
}

func (s *store) refreshMySQL(ctx context.Context) error {
	var revision uint64
	if err := s.db.QueryRowContext(ctx, "SELECT revision FROM admin_store WHERE id=1").Scan(&revision); err != nil {
		return err
	}
	if revision == s.revision {
		return nil
	}
	return s.reloadMySQL(ctx)
}

func (s *store) saveMySQL(next *state) error {
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, "UPDATE admin_store SET revision=revision+1 WHERE id=1 AND revision=?", s.revision)
	if err != nil {
		return err
	}
	changed, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if changed != 1 {
		return resourceConflict("数据已更新，请刷新后重试")
	}
	if err := saveChanges(ctx, tx, s.data, next); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.revision++
	return nil
}

func saveChanges(ctx context.Context, tx *sql.Tx, prev, next *state) error {
	if err := saveIAM(ctx, tx, prev, next); err != nil {
		return err
	}
	return saveDirectory(ctx, tx, prev, next)
}

func queryEach(ctx context.Context, tx *sql.Tx, query string, scan func(*sql.Rows) error) error {
	rows, err := tx.QueryContext(ctx, query)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := scan(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

// Table and assignment names are constants, only values are provided by users.
func writeRow(ctx context.Context, tx *sql.Tx, table, id string, exists bool, assignments string, args ...any) error {
	query := "INSERT INTO " + table + " SET " + assignments + ", id=?"
	if exists {
		query = "UPDATE " + table + " SET " + assignments + " WHERE id=?"
	}
	_, err := tx.ExecContext(ctx, query, append(args, id)...)
	return err
}

func syncRows[T any](ctx context.Context, tx *sql.Tx, table string, oldRows, newRows []T, key func(T) string, write func(T, bool) error) error {
	old := make(map[string]T, len(oldRows))
	for _, item := range oldRows {
		old[key(item)] = item
	}
	if len(oldRows) > 0 {
		keep := make(map[string]bool, len(newRows))
		for _, item := range newRows {
			keep[key(item)] = true
		}
		for id := range old {
			if keep[id] {
				continue
			}
			if _, err := tx.ExecContext(ctx, "DELETE FROM "+table+" WHERE id=?", id); err != nil {
				return err
			}
		}
	}
	for _, item := range newRows {
		prev, exists := old[key(item)]
		if exists && reflect.DeepEqual(prev, item) {
			continue
		}
		if err := write(item, exists); err != nil {
			return fmt.Errorf("write %s: %w", table, err)
		}
	}
	return nil
}
