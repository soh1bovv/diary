// Package export — выгрузка данных пользователя (ZIP с CSV и JSON), резервная копия SQLite,
// восстановление из копии и ежедневный автобэкап.
package export

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
)

// querier — *sql.DB, *sql.Conn или *sql.Tx.
type querier interface {
	QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error)
}

// Table — таблица с данными пользователя.
type Table struct {
	Name    string
	Columns []string
	HasID   bool              // есть INTEGER PRIMARY KEY id
	FKs     map[string]string // колонка → таблица, на которую ссылается (кроме users)
}

// UserTables — все таблицы схемы schema ("main" или имя присоединённой базы) с колонкой user_id,
// кроме sessions, в порядке зависимостей (сначала те, на которые ссылаются).
func UserTables(ctx context.Context, q querier, schema string) ([]Table, error) {
	rows, err := q.QueryContext(ctx, fmt.Sprintf(`SELECT name FROM %q.sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%%' ORDER BY name`, schema))
	if err != nil {
		return nil, err
	}
	var names []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			rows.Close()
			return nil, err
		}
		names = append(names, n)
	}
	rows.Close()
	byName := map[string]*Table{}
	for _, n := range names {
		if n == "sessions" || n == "users" || n == "schema_migrations" {
			continue
		}
		t := &Table{Name: n, FKs: map[string]string{}}
		hasUser := false
		crows, err := q.QueryContext(ctx, fmt.Sprintf(`SELECT name, type, pk FROM pragma_table_info(%s, %s)`, quote(n), quote(schema)))
		if err != nil {
			return nil, err
		}
		for crows.Next() {
			var c, typ string
			var pk int
			if err := crows.Scan(&c, &typ, &pk); err != nil {
				crows.Close()
				return nil, err
			}
			t.Columns = append(t.Columns, c)
			if c == "user_id" {
				hasUser = true
			}
			if c == "id" && pk == 1 {
				t.HasID = true
			}
		}
		crows.Close()
		if !hasUser {
			continue
		}
		frows, err := q.QueryContext(ctx, fmt.Sprintf(`SELECT "table", "from" FROM pragma_foreign_key_list(%s, %s)`, quote(n), quote(schema)))
		if err != nil {
			return nil, err
		}
		for frows.Next() {
			var to, from string
			if err := frows.Scan(&to, &from); err != nil {
				frows.Close()
				return nil, err
			}
			if to != "users" {
				t.FKs[from] = to
			}
		}
		frows.Close()
		byName[n] = t
	}
	// Топологическая сортировка по внешним ключам.
	var order []Table
	state := map[string]int{}
	var visit func(n string) error
	visit = func(n string) error {
		t := byName[n]
		if t == nil || state[n] == 2 {
			return nil
		}
		if state[n] == 1 {
			return fmt.Errorf("цикл внешних ключей у %s", n)
		}
		state[n] = 1
		deps := make([]string, 0, len(t.FKs))
		for _, to := range t.FKs {
			deps = append(deps, to)
		}
		sort.Strings(deps)
		for _, d := range deps {
			if d != n {
				if err := visit(d); err != nil {
					return err
				}
			}
		}
		state[n] = 2
		order = append(order, *t)
		return nil
	}
	keys := make([]string, 0, len(byName))
	for k := range byName {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if err := visit(k); err != nil {
			return nil, err
		}
	}
	return order, nil
}

func quote(s string) string { return "'" + s + "'" }
