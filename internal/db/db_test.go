package db

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestMigrateIdempotentAndBackup(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	backups := filepath.Join(dir, "backups")
	d, err := Open(filepath.Join(dir, "x.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if err := Migrate(ctx, d, backups); err != nil {
		t.Fatal(err)
	}
	// Первая миграция пустой базы копию не делает.
	if ents, _ := os.ReadDir(backups); len(ents) != 0 {
		t.Fatalf("копий %d, ожидалось 0", len(ents))
	}
	// Повторный запуск ничего не делает.
	if err := Migrate(ctx, d, backups); err != nil {
		t.Fatal(err)
	}
	applied, _ := Applied(ctx, d)
	ms, _ := Migrations()
	if len(applied) != len(ms) {
		t.Fatalf("применено %d из %d", len(applied), len(ms))
	}
	// Откатываем последнюю миграцию из журнала: при следующем запуске будет копия перед миграцией.
	last := ms[len(ms)-1].Version
	if len(ms) < 2 {
		t.Skip("нужно минимум две миграции")
	}
	if _, err := d.Exec(`DELETE FROM schema_migrations WHERE version = ?`, last); err != nil {
		t.Fatal(err)
	}
	_ = Migrate(ctx, d, backups) // миграция упадёт (таблицы уже есть), но копия должна появиться
	if ents, _ := os.ReadDir(backups); len(ents) != 1 {
		t.Fatalf("копий %d, ожидалась 1", len(ents))
	}
}
