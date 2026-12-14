package mysql

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"testing"

	"github.com/liuyanqiang/toread/api/internal/domain"
)

// revisionTx accepts only the revision update. The transaction tests use
// unchanged rows so all other SQL would indicate an unexpected write.
type revisionTx struct {
	affected        int64
	commitErr       error
	commitAttempted bool
}

func (tx *revisionTx) Connect(context.Context) (driver.Conn, error) { return tx, nil }
func (tx *revisionTx) Driver() driver.Driver                        { return nil }
func (tx *revisionTx) Begin() (driver.Tx, error)                    { return tx, nil }
func (tx *revisionTx) Close() error                                 { return nil }
func (tx *revisionTx) Rollback() error                              { return nil }
func (tx *revisionTx) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("unexpected prepare")
}

func (tx *revisionTx) ExecContext(_ context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	if query != "UPDATE admin_store SET revision=revision+1 WHERE id=1 AND revision=?" ||
		len(args) != 1 || args[0].Value != int64(7) {
		return nil, errors.New("expected conditional update of revision 7")
	}
	return driver.RowsAffected(tx.affected), nil
}

func (tx *revisionTx) Commit() error {
	tx.commitAttempted = true
	return tx.commitErr
}

func TestTransactPublishesOnlyCommittedState(t *testing.T) {
	failure := errors.New("commit failed")
	for _, tc := range []struct {
		name      string
		affected  int64
		commitErr error
		wantErr   error
	}{
		{"stale revision", 0, nil, domain.ErrConflict},
		{"commit failed", 1, failure, failure},
		{"committed", 1, nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tx := &revisionTx{affected: tc.affected, commitErr: tc.commitErr}
			initial := &domain.State{}
			s := &Store{db: sql.OpenDB(tx), data: initial, revision: 7}
			defer s.Close()
			err := s.Transact(func(*domain.State) error { return nil })
			if !errors.Is(err, tc.wantErr) || tx.commitAttempted != (tc.affected == 1) {
				t.Fatalf("Transact returned %v, commit attempted %t", err, tx.commitAttempted)
			}
			if tc.wantErr == nil {
				if s.data == initial || s.revision != 8 {
					t.Fatal("committed snapshot not published")
				}
			} else if s.data != initial || s.revision != 7 {
				t.Fatal("failed transaction changed the cached snapshot")
			}
		})
	}
}

func TestTransactAbortedUpdateIsIsolated(t *testing.T) {
	initial := &domain.State{Roles: []domain.Role{{PermissionKeys: []string{"audit.read"}}}}
	s := &Store{data: initial, revision: 7}
	failure := errors.New("invalid change")
	err := s.Transact(func(next *domain.State) error {
		next.Roles[0].PermissionKeys[0] = "login_logs.read"
		return failure
	})
	if err != failure || s.data != initial || s.revision != 7 || initial.Roles[0].PermissionKeys[0] != "audit.read" {
		t.Fatal("aborted update changed the cached snapshot")
	}
}
