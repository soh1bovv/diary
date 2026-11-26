// Package finance — счета, категории, траты и доходы, депозиты, подписки, кредиты, долги.
package finance

import (
	"context"
	"database/sql"
)

// Account — счёт пользователя.
type Account struct {
	ID             int64
	Name           string
	Currency       string
	Kind           string
	OpeningBalance int64
}

// Category — категория трат или доходов.
type Category struct {
	ID            int64
	Name          string
	Kind          string
	MonthlyBudget sql.NullInt64
}

// Store — SQL-доступ к финансам. Каждый запрос фильтруется по user_id.
type Store struct{ DB *sql.DB }

// Accounts — счета пользователя по порядку.
func (s *Store) Accounts(ctx context.Context, uid int64) ([]Account, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, name, currency, kind, opening_balance FROM accounts WHERE user_id = ? ORDER BY sort, id`, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Account
	for rows.Next() {
		var a Account
		if err := rows.Scan(&a.ID, &a.Name, &a.Currency, &a.Kind, &a.OpeningBalance); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// Account — один счёт пользователя.
func (s *Store) Account(ctx context.Context, uid, id int64) (*Account, error) {
	var a Account
	err := s.DB.QueryRowContext(ctx, `SELECT id, name, currency, kind, opening_balance FROM accounts WHERE user_id = ? AND id = ?`, uid, id).
		Scan(&a.ID, &a.Name, &a.Currency, &a.Kind, &a.OpeningBalance)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return &a, err
}

// Categories — категории вида kind (expense/income).
func (s *Store) Categories(ctx context.Context, uid int64, kind string) ([]Category, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, name, kind, monthly_budget FROM categories WHERE user_id = ? AND kind = ? ORDER BY sort, id`, uid, kind)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Category
	for rows.Next() {
		var c Category
		if err := rows.Scan(&c.ID, &c.Name, &c.Kind, &c.MonthlyBudget); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// Category — одна категория пользователя.
func (s *Store) Category(ctx context.Context, uid, id int64) (*Category, error) {
	var c Category
	err := s.DB.QueryRowContext(ctx, `SELECT id, name, kind, monthly_budget FROM categories WHERE user_id = ? AND id = ?`, uid, id).
		Scan(&c.ID, &c.Name, &c.Kind, &c.MonthlyBudget)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return &c, err
}
