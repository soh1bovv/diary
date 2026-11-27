package export

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"diary/internal/db"
)

// ErrBadBackup — файл не похож на резервную копию дневника (текст показывается пользователю).
var ErrBadBackup = errors.New("Это не резервная копия дневника или файл повреждён")

func randomHex() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

func (s *Service) tmpDir() (string, error) {
	return s.TmpDir, os.MkdirAll(s.TmpDir, 0o700)
}

// Backup делает копию базы через VACUUM INTO, оставляет в ней только данные пользователя uid
// (без пароля и сессий) и возвращает путь к временному файлу. Файл удаляет вызывающий.
func (s *Service) Backup(ctx context.Context, uid int64) (string, error) {
	dir, err := s.tmpDir()
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, "backup-"+randomHex()+".db")
	if err := db.BackupTo(ctx, s.DB, path); err != nil {
		return "", err
	}
	if err := keepOnlyUser(ctx, path, uid); err != nil {
		os.Remove(path)
		return "", err
	}
	return path, nil
}

func keepOnlyUser(ctx context.Context, path string, uid int64) error {
	d, err := db.Open(path)
	if err != nil {
		return err
	}
	defer d.Close()
	if _, err := d.ExecContext(ctx, `PRAGMA foreign_keys = OFF`); err != nil {
		return err
	}
	tables, err := UserTables(ctx, d, "main")
	if err != nil {
		return err
	}
	for i := len(tables) - 1; i >= 0; i-- {
		if _, err := d.ExecContext(ctx, fmt.Sprintf(`DELETE FROM %q WHERE user_id <> ?`, tables[i].Name), uid); err != nil {
			return err
		}
	}
	for _, q := range []string{`DELETE FROM sessions`, `DELETE FROM users WHERE id <> ?`, `UPDATE users SET pass_hash = ''`} {
		args := []any{}
		if strings.Contains(q, "?") {
			args = append(args, uid)
		}
		if _, err := d.ExecContext(ctx, q, args...); err != nil {
			return err
		}
	}
	_, err = d.ExecContext(ctx, `PRAGMA journal_mode = DELETE; VACUUM`)
	return err
}

// Plan — что лежит в загруженной копии (для подтверждения «Текущие данные будут заменены»).
type Plan struct {
	Token    string
	UserName string
	Counts   map[string]int64
	Total    int64
}

var tokenRe = regexp.MustCompile(`^[0-9a-f]{64}$`)

func (s *Service) restorePath(token string) (string, error) {
	if !tokenRe.MatchString(token) {
		return "", ErrBadBackup
	}
	return filepath.Join(s.TmpDir, "restore-"+token+".db"), nil
}

// Prepare сохраняет загруженный файл, проверяет схему (старую копию доводит миграциями до текущей)
// и возвращает план восстановления.
func (s *Service) Prepare(ctx context.Context, src *os.File, currentName string) (*Plan, error) {
	dir, err := s.tmpDir()
	if err != nil {
		return nil, err
	}
	token := randomHex()
	path := filepath.Join(dir, "restore-"+token+".db")
	if err := copyFile(src, path); err != nil {
		return nil, err
	}
	plan, err := inspect(ctx, path, currentName)
	if err != nil {
		os.Remove(path)
		return nil, err
	}
	plan.Token = token
	return plan, nil
}

func copyFile(src *os.File, dst string) error {
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := src.Seek(0, 0); err != nil {
		out.Close()
		return err
	}
	if _, err := out.ReadFrom(src); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func inspect(ctx context.Context, path, currentName string) (*Plan, error) {
	head := make([]byte, 16)
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	n, _ := f.Read(head)
	f.Close()
	if n < 16 || string(head) != "SQLite format 3\x00" {
		return nil, ErrBadBackup
	}
	d, err := db.Open(path)
	if err != nil {
		return nil, ErrBadBackup
	}
	defer d.Close()
	var ok int
	if err := d.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name IN ('schema_migrations','users')`).Scan(&ok); err != nil || ok != 2 {
		return nil, ErrBadBackup
	}
	known := map[string]bool{}
	ms, _ := db.Migrations()
	for _, m := range ms {
		known[m.Version] = true
	}
	applied, err := db.Applied(ctx, d)
	if err != nil {
		return nil, ErrBadBackup
	}
	for v := range applied {
		if !known[v] {
			return nil, errors.New("Копия сделана более новой версией приложения. Обновите приложение и попробуйте снова")
		}
	}
	if err := db.Migrate(ctx, d, ""); err != nil {
		return nil, ErrBadBackup
	}
	uid, name, err := sourceUser(ctx, d, currentName)
	if err != nil {
		return nil, err
	}
	plan := &Plan{UserName: name, Counts: map[string]int64{}}
	tables, err := UserTables(ctx, d, "main")
	if err != nil {
		return nil, ErrBadBackup
	}
	for _, t := range tables {
		var c int64
		if err := d.QueryRowContext(ctx, fmt.Sprintf(`SELECT COUNT(*) FROM %q WHERE user_id = ?`, t.Name), uid).Scan(&c); err != nil {
			return nil, ErrBadBackup
		}
		plan.Counts[t.Name] = c
		plan.Total += c
	}
	return plan, nil
}

// sourceUser — чьи данные берём из копии: единственный пользователь или пользователь с тем же именем.
func sourceUser(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, currentName string) (int64, string, error) {
	rows, err := q.QueryContext(ctx, `SELECT id, name FROM users ORDER BY id`)
	if err != nil {
		return 0, "", ErrBadBackup
	}
	defer rows.Close()
	type u struct {
		id   int64
		name string
	}
	var us []u
	for rows.Next() {
		var x u
		if err := rows.Scan(&x.id, &x.name); err != nil {
			return 0, "", ErrBadBackup
		}
		us = append(us, x)
	}
	switch {
	case len(us) == 1:
		return us[0].id, us[0].name, nil
	case len(us) == 0:
		return 0, "", errors.New("В копии нет данных пользователя")
	}
	for _, x := range us {
		if strings.EqualFold(x.name, currentName) {
			return x.id, x.name, nil
		}
	}
	return 0, "", errors.New("В копии несколько пользователей, и ни один не совпадает с вашим именем")
}

// Restore заменяет данные пользователя uid данными из подготовленной копии.
// Перед заменой делается автоматическая копия всей текущей базы. Возвращает путь к этой копии.
func (s *Service) Restore(ctx context.Context, token string, uid int64, currentName string) (string, error) {
	path, err := s.restorePath(token)
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(path); err != nil {
		return "", errors.New("Загруженная копия не найдена. Загрузите файл ещё раз")
	}
	before := filepath.Join(s.BackupDir, "before-restore-"+time.Now().UTC().Format("20060102-150405")+".db")
	if err := db.BackupTo(ctx, s.DB, before); err != nil {
		return "", fmt.Errorf("копия перед восстановлением: %w", err)
	}
	conn, err := s.DB.Conn(ctx)
	if err != nil {
		return "", err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, `ATTACH DATABASE ? AS src`, path); err != nil {
		return "", ErrBadBackup
	}
	defer conn.ExecContext(context.Background(), `DETACH DATABASE src`)
	if err := replaceUserData(ctx, conn, uid, currentName); err != nil {
		return "", err
	}
	conn.ExecContext(ctx, `DETACH DATABASE src`)
	os.Remove(path)
	return before, nil
}

func replaceUserData(ctx context.Context, conn *sql.Conn, uid int64, currentName string) error {
	srcRows, err := conn.QueryContext(ctx, `SELECT id, name FROM src.users ORDER BY id`)
	if err != nil {
		return ErrBadBackup
	}
	srcRows.Close()
	srcUID, _, err := sourceUser(ctx, prefixed{conn}, currentName)
	if err != nil {
		return err
	}
	tables, err := UserTables(ctx, conn, "main")
	if err != nil {
		return err
	}
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for i := len(tables) - 1; i >= 0; i-- {
		if _, err := tx.ExecContext(ctx, fmt.Sprintf(`DELETE FROM main.%q WHERE user_id = ?`, tables[i].Name), uid); err != nil {
			return err
		}
	}
	idmap := map[string]map[int64]int64{}
	for _, t := range tables {
		rows, err := rowsOf(ctx, tx, "src", t, srcUID)
		if err != nil {
			return ErrBadBackup
		}
		idmap[t.Name] = map[int64]int64{}
		var cols []string
		var idx []int
		idCol := -1
		for i, c := range t.Columns {
			if c == "id" && t.HasID {
				idCol = i
				continue
			}
			cols = append(cols, fmt.Sprintf("%q", c))
			idx = append(idx, i)
		}
		ph := strings.TrimSuffix(strings.Repeat("?, ", len(cols)), ", ")
		ins := fmt.Sprintf(`INSERT INTO main.%q (%s) VALUES (%s)`, t.Name, strings.Join(cols, ", "), ph)
		for _, r := range rows {
			args := make([]any, len(idx))
			for j, i := range idx {
				c := t.Columns[i]
				v := r[i]
				switch {
				case c == "user_id":
					v = uid
				case t.FKs[c] != "" && v != nil:
					old, _ := v.(int64)
					nv, ok := idmap[t.FKs[c]][old]
					if !ok {
						return fmt.Errorf("%w: ссылка %s.%s без записи", ErrBadBackup, t.Name, c)
					}
					v = nv
				}
				args[j] = v
			}
			res, err := tx.ExecContext(ctx, ins, args...)
			if err != nil {
				return fmt.Errorf("восстановление %s: %w", t.Name, err)
			}
			if idCol >= 0 {
				nid, _ := res.LastInsertId()
				old, _ := r[idCol].(int64)
				idmap[t.Name][old] = nid
			}
		}
	}
	return tx.Commit()
}

// prefixed читает users из присоединённой копии.
type prefixed struct{ c *sql.Conn }

func (p prefixed) QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error) {
	return p.c.QueryContext(ctx, strings.Replace(q, "FROM users", "FROM src.users", 1), args...)
}

// DiscardPrepared удаляет загруженную, но не подтверждённую копию.
func (s *Service) DiscardPrepared(token string) {
	if p, err := s.restorePath(token); err == nil {
		os.Remove(p)
	}
}

// Daily делает автокопию всей базы раз в сутки (auto-YYYY-MM-DD.db) и хранит последние keep штук.
func (s *Service) Daily(ctx context.Context, now time.Time, keep int) (bool, error) {
	if err := os.MkdirAll(s.BackupDir, 0o700); err != nil {
		return false, err
	}
	path := filepath.Join(s.BackupDir, "auto-"+now.Format("2006-01-02")+".db")
	made := false
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		if err := db.BackupTo(ctx, s.DB, path); err != nil {
			return false, err
		}
		made = true
	}
	ents, err := os.ReadDir(s.BackupDir)
	if err != nil {
		return made, err
	}
	var autos []string
	for _, e := range ents {
		if strings.HasPrefix(e.Name(), "auto-") && strings.HasSuffix(e.Name(), ".db") {
			autos = append(autos, e.Name())
		}
	}
	sort.Strings(autos)
	for len(autos) > keep {
		os.Remove(filepath.Join(s.BackupDir, autos[0]))
		autos = autos[1:]
	}
	return made, nil
}
