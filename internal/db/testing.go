package db

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
)

// OpenTest открывает временную базу в t.TempDir() со всеми миграциями.
func OpenTest(t testing.TB) *sql.DB {
	t.Helper()
	d, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	if err := Migrate(context.Background(), d, ""); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	return d
}
