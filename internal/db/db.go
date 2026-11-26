// Package db открывает SQLite и применяет встроенные миграции.
package db

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

// Open открывает (или создаёт) базу по пути и включает внешние ключи, WAL и ожидание блокировок.
func Open(path string) (*sql.DB, error) {
	if dir := filepath.Dir(path); dir != "" {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, err
		}
	}
	dsn := "file:" + path + "?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=synchronous(NORMAL)&_txlock=immediate"
	d, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	// SQLite лучше всего работает с одним писателем; одно соединение исключает SQLITE_BUSY.
	d.SetMaxOpenConns(1)
	if err := d.Ping(); err != nil {
		d.Close()
		return nil, err
	}
	return d, nil
}

// Migration — один SQL-файл миграции.
type Migration struct {
	Version string
	SQL     string
}

// Migrations возвращает встроенные миграции по порядку.
func Migrations() ([]Migration, error) {
	ents, err := fs.ReadDir(migrationsFS, "migrations")
	if err != nil {
		return nil, err
	}
	var out []Migration
	for _, e := range ents {
		if !strings.HasSuffix(e.Name(), ".sql") {
			continue
		}
		b, err := migrationsFS.ReadFile("migrations/" + e.Name())
		if err != nil {
			return nil, err
		}
		out = append(out, Migration{Version: strings.TrimSuffix(e.Name(), ".sql"), SQL: string(b)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Version < out[j].Version })
	return out, nil
}

// LatestVersion — версия последней встроенной миграции.
func LatestVersion() string {
	ms, _ := Migrations()
	if len(ms) == 0 {
		return ""
	}
	return ms[len(ms)-1].Version
}

// Applied возвращает применённые версии.
func Applied(ctx context.Context, d *sql.DB) (map[string]bool, error) {
	if _, err := d.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (version TEXT PRIMARY KEY, applied_at TEXT NOT NULL)`); err != nil {
		return nil, err
	}
	rows, err := d.QueryContext(ctx, `SELECT version FROM schema_migrations`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	m := map[string]bool{}
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		m[v] = true
	}
	return m, rows.Err()
}

// Migrate применяет недостающие миграции. Миграции только вперёд.
// Если в базе уже есть данные (хотя бы одна применённая миграция), перед применением
// делается копия файла в backupDir (если backupDir не пуст).
func Migrate(ctx context.Context, d *sql.DB, backupDir string) error {
	ms, err := Migrations()
	if err != nil {
		return err
	}
	applied, err := Applied(ctx, d)
	if err != nil {
		return err
	}
	var pending []Migration
	for _, m := range ms {
		if !applied[m.Version] {
			pending = append(pending, m)
		}
	}
	if len(pending) == 0 {
		return nil
	}
	if len(applied) > 0 && backupDir != "" {
		name := fmt.Sprintf("before-%s-%s.db", pending[0].Version, time.Now().UTC().Format("20060102-150405"))
		if err := BackupTo(ctx, d, filepath.Join(backupDir, name)); err != nil {
			return fmt.Errorf("копия перед миграцией: %w", err)
		}
	}
	for _, m := range pending {
		tx, err := d.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, m.SQL); err != nil {
			tx.Rollback()
			return fmt.Errorf("миграция %s: %w", m.Version, err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations(version, applied_at) VALUES(?, ?)`, m.Version, time.Now().UTC().Format(time.RFC3339)); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

// BackupTo сохраняет согласованную копию базы в файл через VACUUM INTO.
func BackupTo(ctx context.Context, d *sql.DB, path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	_ = os.Remove(path)
	_, err := d.ExecContext(ctx, `VACUUM INTO ?`, path)
	return err
}

// Now — текущее время в UTC в формате для created_at.
func Now() string { return time.Now().UTC().Format(time.RFC3339) }

// softTables — таблицы, у которых есть deleted_at и user_id. Имя таблицы никогда не берётся из ввода.
var softTables = map[string]bool{}

// RegisterSoftDelete разрешает SoftDelete/Restore для таблицы (вызывается модулями при инициализации).
func RegisterSoftDelete(table string) { softTables[table] = true }

// SoftDelete помечает запись удалённой. Возвращает false, если записи нет у этого пользователя.
func SoftDelete(ctx context.Context, d *sql.DB, table string, userID, id int64) (bool, error) {
	if !softTables[table] {
		return false, fmt.Errorf("таблица %q не поддерживает мягкое удаление", table)
	}
	res, err := d.ExecContext(ctx, `UPDATE `+table+` SET deleted_at = ? WHERE id = ? AND user_id = ? AND deleted_at IS NULL`, Now(), id, userID)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n == 1, nil
}

// Restore снимает пометку удаления.
func Restore(ctx context.Context, d *sql.DB, table string, userID, id int64) (bool, error) {
	if !softTables[table] {
		return false, fmt.Errorf("таблица %q не поддерживает мягкое удаление", table)
	}
	res, err := d.ExecContext(ctx, `UPDATE `+table+` SET deleted_at = NULL WHERE id = ? AND user_id = ? AND deleted_at IS NOT NULL`, id, userID)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n == 1, nil
}
