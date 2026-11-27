package export

import (
	"archive/zip"
	"context"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"time"

	"diary/internal/db"
)

// Service — экспорт, бэкап и восстановление.
type Service struct {
	DB        *sql.DB
	BackupDir string
	TmpDir    string
}

// Rows — строки таблицы пользователя.
func rowsOf(ctx context.Context, q querier, schema string, t Table, uid int64) ([][]any, error) {
	cols := ""
	for i, c := range t.Columns {
		if i > 0 {
			cols += ", "
		}
		cols += fmt.Sprintf("%q", c)
	}
	order := ""
	if t.HasID {
		order = " ORDER BY id"
	}
	rows, err := q.QueryContext(ctx, fmt.Sprintf(`SELECT %s FROM %q.%q WHERE user_id = ?%s`, cols, schema, t.Name, order), uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out [][]any
	for rows.Next() {
		vals := make([]any, len(t.Columns))
		ptrs := make([]any, len(vals))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		for i, v := range vals {
			if b, ok := v.([]byte); ok {
				vals[i] = string(b)
			}
		}
		out = append(out, vals)
	}
	return out, rows.Err()
}

func cell(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case int64:
		return strconv.FormatInt(x, 10)
	case string:
		return x
	default:
		return fmt.Sprint(x)
	}
}

// Snapshot — JSON-снимок данных пользователя.
type Snapshot struct {
	Format     string                      `json:"format"`
	Schema     string                      `json:"schema_version"`
	ExportedAt string                      `json:"exported_at"`
	User       map[string]any              `json:"user"`
	Tables     map[string][]map[string]any `json:"tables"`
}

// Snapshot собирает все данные пользователя (без пароля и сессий).
func (s *Service) Snapshot(ctx context.Context, uid int64) (*Snapshot, []Table, map[string][][]any, error) {
	tables, err := UserTables(ctx, s.DB, "main")
	if err != nil {
		return nil, nil, nil, err
	}
	snap := &Snapshot{Format: "diary-export-1", Schema: db.LatestVersion(), ExportedAt: time.Now().UTC().Format(time.RFC3339), Tables: map[string][]map[string]any{}}
	var name, created string
	if err := s.DB.QueryRowContext(ctx, `SELECT name, created_at FROM users WHERE id = ?`, uid).Scan(&name, &created); err != nil {
		return nil, nil, nil, err
	}
	snap.User = map[string]any{"id": uid, "name": name, "created_at": created}
	all := map[string][][]any{}
	for _, t := range tables {
		rows, err := rowsOf(ctx, s.DB, "main", t, uid)
		if err != nil {
			return nil, nil, nil, err
		}
		all[t.Name] = rows
		objs := make([]map[string]any, 0, len(rows))
		for _, r := range rows {
			o := map[string]any{}
			for i, c := range t.Columns {
				o[c] = r[i]
			}
			objs = append(objs, o)
		}
		snap.Tables[t.Name] = objs
	}
	return snap, tables, all, nil
}

// WriteZIP пишет ZIP: по CSV на каждую таблицу пользователя и snapshot.json.
func (s *Service) WriteZIP(ctx context.Context, w io.Writer, uid int64) error {
	snap, tables, all, err := s.Snapshot(ctx, uid)
	if err != nil {
		return err
	}
	zw := zip.NewWriter(w)
	for _, t := range tables {
		f, err := zw.Create(t.Name + ".csv")
		if err != nil {
			return err
		}
		// BOM, чтобы Excel открыл кириллицу.
		f.Write([]byte("\xef\xbb\xbf"))
		cw := csv.NewWriter(f)
		cw.Write(t.Columns)
		for _, r := range all[t.Name] {
			rec := make([]string, len(r))
			for i, v := range r {
				rec[i] = cell(v)
			}
			cw.Write(rec)
		}
		cw.Flush()
		if err := cw.Error(); err != nil {
			return err
		}
	}
	f, err := zw.Create("snapshot.json")
	if err != nil {
		return err
	}
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	if err := enc.Encode(snap); err != nil {
		return err
	}
	return zw.Close()
}
