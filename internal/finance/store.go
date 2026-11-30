// Package finance — счета, категории, траты и доходы, депозиты, подписки, кредиты, долги.
package finance

import (
	"context"
	"database/sql"
	"strings"

	"diary/internal/db"
)

// Account — счёт пользователя.
type Account struct {
	ID             int64
	Name           string
	Currency       string
	Kind           string
	OpeningBalance int64
	Archived       bool
}

// Category — категория трат или доходов.
type Category struct {
	ID            int64
	Name          string
	Kind          string
	MonthlyBudget sql.NullInt64
	Archived      bool
}

// Store — SQL-доступ к финансам. Каждый запрос фильтруется по user_id.
type Store struct{ DB *sql.DB }

const accountCols = `id, name, currency, kind, opening_balance, archived_at IS NOT NULL`

func scanAccounts(rows *sql.Rows, err error) ([]Account, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Account
	for rows.Next() {
		var a Account
		if err := rows.Scan(&a.ID, &a.Name, &a.Currency, &a.Kind, &a.OpeningBalance, &a.Archived); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// Accounts — активные (не скрытые) счета пользователя по порядку: для форм и таблеток остатков.
func (s *Store) Accounts(ctx context.Context, uid int64) ([]Account, error) {
	return scanAccounts(s.DB.QueryContext(ctx, `SELECT `+accountCols+` FROM accounts WHERE user_id = ? AND archived_at IS NULL ORDER BY sort, id`, uid))
}

// AllAccounts — все счета, включая скрытые (для настроек).
func (s *Store) AllAccounts(ctx context.Context, uid int64) ([]Account, error) {
	return scanAccounts(s.DB.QueryContext(ctx, `SELECT `+accountCols+` FROM accounts WHERE user_id = ? ORDER BY archived_at IS NOT NULL, sort, id`, uid))
}

// Account — один счёт пользователя (в том числе скрытый).
func (s *Store) Account(ctx context.Context, uid, id int64) (*Account, error) {
	as, err := scanAccounts(s.DB.QueryContext(ctx, `SELECT `+accountCols+` FROM accounts WHERE user_id = ? AND id = ?`, uid, id))
	if err != nil || len(as) == 0 {
		return nil, err
	}
	return &as[0], nil
}

const categoryCols = `id, name, kind, monthly_budget, archived_at IS NOT NULL`

func scanCategories(rows *sql.Rows, err error) ([]Category, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Category
	for rows.Next() {
		var c Category
		if err := rows.Scan(&c.ID, &c.Name, &c.Kind, &c.MonthlyBudget, &c.Archived); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// Categories — активные категории вида kind (expense/income): для форм.
func (s *Store) Categories(ctx context.Context, uid int64, kind string) ([]Category, error) {
	return scanCategories(s.DB.QueryContext(ctx, `SELECT `+categoryCols+` FROM categories WHERE user_id = ? AND kind = ? AND archived_at IS NULL ORDER BY sort, id`, uid, kind))
}

// AllCategories — все категории вида kind, включая скрытые (для настроек, матрицы и бюджетов).
func (s *Store) AllCategories(ctx context.Context, uid int64, kind string) ([]Category, error) {
	return scanCategories(s.DB.QueryContext(ctx, `SELECT `+categoryCols+` FROM categories WHERE user_id = ? AND kind = ? ORDER BY sort, id`, uid, kind))
}

// Category — одна категория пользователя (в том числе скрытая).
func (s *Store) Category(ctx context.Context, uid, id int64) (*Category, error) {
	cs, err := scanCategories(s.DB.QueryContext(ctx, `SELECT `+categoryCols+` FROM categories WHERE user_id = ? AND id = ?`, uid, id))
	if err != nil || len(cs) == 0 {
		return nil, err
	}
	return &cs[0], nil
}

// NameTaken — есть ли у пользователя категория того же вида (или счёт, если kind == "") с таким именем без учёта регистра.
func (s *Store) NameTaken(ctx context.Context, uid int64, table, kind, name string, exceptID int64) (bool, error) {
	var names []Category
	var err error
	if table == "categories" {
		names, err = s.AllCategories(ctx, uid, kind)
	} else {
		var as []Account
		as, err = s.AllAccounts(ctx, uid)
		for _, a := range as {
			names = append(names, Category{ID: a.ID, Name: a.Name})
		}
	}
	if err != nil {
		return false, err
	}
	key := strings.ToLower(strings.TrimSpace(name))
	for _, n := range names {
		if n.ID != exceptID && strings.ToLower(n.Name) == key {
			return true, nil
		}
	}
	return false, nil
}

// SaveCategory создаёт (id == 0) или переименовывает категорию; бюджет задаётся только для трат.
func (s *Store) SaveCategory(ctx context.Context, uid, id int64, kind, name string, budget *int64) (int64, bool, error) {
	var b any
	if budget != nil && kind == Expense {
		b = *budget
	}
	if id == 0 {
		res, err := s.DB.ExecContext(ctx, `INSERT INTO categories(user_id, name, kind, monthly_budget, sort, created_at)
			VALUES(?, ?, ?, ?, (SELECT COALESCE(MAX(sort), -1) + 1 FROM categories WHERE user_id = ? AND kind = ?), ?)`, uid, name, kind, b, uid, kind, db.Now())
		if err != nil {
			return 0, false, err
		}
		nid, _ := res.LastInsertId()
		return nid, true, nil
	}
	ok, err := affected(s.DB.ExecContext(ctx, `UPDATE categories SET name = ?, monthly_budget = ? WHERE id = ? AND user_id = ?`, name, b, id, uid))
	return id, ok, err
}

// SaveAccount создаёт (id == 0) или меняет счёт. Валюта задаётся только при создании.
func (s *Store) SaveAccount(ctx context.Context, uid, id int64, name, currency string, opening int64) (int64, bool, error) {
	if id == 0 {
		kind := "card"
		if currency == "USD" {
			kind = "usd"
		}
		res, err := s.DB.ExecContext(ctx, `INSERT INTO accounts(user_id, name, currency, kind, opening_balance, sort, created_at)
			VALUES(?, ?, ?, ?, ?, (SELECT COALESCE(MAX(sort), -1) + 1 FROM accounts WHERE user_id = ?), ?)`, uid, name, currency, kind, opening, uid, db.Now())
		if err != nil {
			return 0, false, err
		}
		nid, _ := res.LastInsertId()
		return nid, true, nil
	}
	ok, err := affected(s.DB.ExecContext(ctx, `UPDATE accounts SET name = ?, opening_balance = ? WHERE id = ? AND user_id = ?`, name, opening, id, uid))
	return id, ok, err
}

// SetArchived скрывает или возвращает категорию либо счёт (table — "categories" или "accounts").
func (s *Store) SetArchived(ctx context.Context, table string, uid, id int64, archived bool) (bool, error) {
	if table != "categories" && table != "accounts" {
		return false, nil
	}
	var v any
	if archived {
		v = db.Now()
	}
	return affected(s.DB.ExecContext(ctx, `UPDATE `+table+` SET archived_at = ? WHERE id = ? AND user_id = ?`, v, id, uid))
}

func hasCategory(cs []Category, id int64) bool {
	for _, c := range cs {
		if c.ID == id {
			return true
		}
	}
	return false
}

func hasAccount(as []Account, id int64) bool {
	for _, a := range as {
		if a.ID == id {
			return true
		}
	}
	return false
}
