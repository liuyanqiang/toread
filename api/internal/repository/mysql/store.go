package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strings"
	"time"

	driver "github.com/go-sql-driver/mysql"

	"github.com/liuyanqiang/toread/api/internal/domain"
)

// Store caches one committed database revision. The service serializes access
// across Snapshot, authorization checks and Transact.
type Store struct {
	db       *sql.DB
	data     *domain.State
	revision uint64
}

// Open loads an existing installation. Supplying a seed function also enables
// schema initialization; seed is called only for an empty database.
func Open(cfg *driver.Config, schema string, seed func() (*domain.State, error)) (*Store, error) {
	connector, err := driver.NewConnector(cfg)
	if err != nil {
		return nil, err
	}
	db := sql.OpenDB(connector)
	db.SetMaxOpenConns(4)
	db.SetConnMaxLifetime(5 * time.Minute)
	s := &Store{db: db}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if seed != nil {
		err = s.initialize(ctx, schema, seed)
	}
	if err == nil {
		err = s.reload(ctx)
	}
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("MySQL storage (run make db-init for a new database): %w", err)
	}
	return s, nil
}

// DDL is idempotent. The initial data and the singleton revision are committed together.
func (s *Store) initialize(ctx context.Context, schema string, seed func() (*domain.State, error)) error {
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
	initial, err := seed()
	if err != nil {
		return err
	}
	if err := saveChanges(ctx, tx, &domain.State{}, initial); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO admin_store (id,revision) VALUES (1,1)"); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) reload(ctx context.Context) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var revision uint64
	if err := tx.QueryRowContext(ctx, "SELECT revision FROM admin_store WHERE id=1").Scan(&revision); err != nil {
		return err
	}
	data := &domain.State{}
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

func (s *Store) Close() error {
	return s.db.Close()
}

// Snapshot returns the current read-only state, refreshing the cache if
// another instance committed a newer revision.
func (s *Store) Snapshot(ctx context.Context) (*domain.State, error) {
	var revision uint64
	if err := s.db.QueryRowContext(ctx, "SELECT revision FROM admin_store WHERE id=1").Scan(&revision); err != nil {
		return nil, err
	}
	if revision != s.revision {
		if err := s.reload(ctx); err != nil {
			return nil, err
		}
	}
	return s.data, nil
}

// Transact commits changes only against the revision used for authorization.
// A stale writer must obtain a fresh snapshot and repeat its permission checks.
func (s *Store) Transact(update func(*domain.State) error) error {
	next := s.data.Clone()
	if err := update(next); err != nil {
		return err
	}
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
		return domain.ErrConflict
	}
	if err := saveChanges(ctx, tx, s.data, next); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.data = next
	s.revision++
	return nil
}

func saveChanges(ctx context.Context, tx *sql.Tx, prev, next *domain.State) error {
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
