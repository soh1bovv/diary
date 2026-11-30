package finance

import (
	"context"
	"database/sql"

	"diary/internal/db"
	"diary/internal/money"
)

func init() { db.RegisterSoftDelete("transactions") }

// Kinds.
const (
	Expense = "expense"
	Income  = "income"
)

// Tx — трата или доход.
type Tx struct {
	ID           int64
	Kind         string
	AccountID    int64
	AccountName  string
	CategoryID   int64
	CategoryName string
	Amount       int64
	Currency     string
	OccurredOn   string // YYYY-MM-DD
	Note         string
}

const txSelect = `SELECT t.id, t.kind, t.account_id, a.name, t.category_id, c.name, t.amount, t.currency, t.occurred_on, t.note
	FROM transactions t JOIN accounts a ON a.id = t.account_id JOIN categories c ON c.id = t.category_id`

func scanTxs(rows *sql.Rows) ([]Tx, error) {
	defer rows.Close()
	var out []Tx
	for rows.Next() {
		var t Tx
		if err := rows.Scan(&t.ID, &t.Kind, &t.AccountID, &t.AccountName, &t.CategoryID, &t.CategoryName, &t.Amount, &t.Currency, &t.OccurredOn, &t.Note); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// TxFilter — выборка операций. Даты — YYYY-MM-DD, To не включается.
type TxFilter struct {
	Kind       string
	From, To   string
	CategoryID int64
}

// ListTx — операции пользователя за период, новые сверху.
func (s *Store) ListTx(ctx context.Context, uid int64, f TxFilter) ([]Tx, error) {
	q := txSelect + ` WHERE t.user_id = ? AND t.deleted_at IS NULL AND t.kind = ? AND t.occurred_on >= ? AND t.occurred_on < ?`
	args := []any{uid, f.Kind, f.From, f.To}
	if f.CategoryID != 0 {
		q += ` AND t.category_id = ?`
		args = append(args, f.CategoryID)
	}
	rows, err := s.DB.QueryContext(ctx, q+` ORDER BY t.occurred_on DESC, t.id DESC`, args...)
	if err != nil {
		return nil, err
	}
	return scanTxs(rows)
}

// GetTx — одна операция пользователя (неудалённая).
func (s *Store) GetTx(ctx context.Context, uid, id int64) (*Tx, error) {
	rows, err := s.DB.QueryContext(ctx, txSelect+` WHERE t.user_id = ? AND t.id = ? AND t.deleted_at IS NULL`, uid, id)
	if err != nil {
		return nil, err
	}
	ts, err := scanTxs(rows)
	if err != nil || len(ts) == 0 {
		return nil, err
	}
	return &ts[0], nil
}

// TxInput — данные формы операции.
type TxInput struct {
	Kind       string
	AccountID  int64
	CategoryID int64
	Amount     int64
	OccurredOn string
	Note       string
}

// SaveTx создаёт (id == 0) или обновляет операцию. Счёт и категория должны принадлежать пользователю,
// валюта берётся из счёта. Возвращает false, если что-то не найдено.
func (s *Store) SaveTx(ctx context.Context, uid, id int64, in TxInput) (int64, bool, error) {
	acc, err := s.Account(ctx, uid, in.AccountID)
	if err != nil || acc == nil {
		return 0, false, err
	}
	cat, err := s.Category(ctx, uid, in.CategoryID)
	if err != nil || cat == nil || cat.Kind != in.Kind {
		return 0, false, err
	}
	if id == 0 {
		res, err := s.DB.ExecContext(ctx, `INSERT INTO transactions(user_id, kind, account_id, category_id, amount, currency, occurred_on, note, created_at)
			VALUES(?,?,?,?,?,?,?,?,?)`, uid, in.Kind, acc.ID, cat.ID, in.Amount, acc.Currency, in.OccurredOn, in.Note, db.Now())
		if err != nil {
			return 0, false, err
		}
		id, _ = res.LastInsertId()
		return id, true, nil
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE transactions SET account_id=?, category_id=?, amount=?, currency=?, occurred_on=?, note=?
		WHERE id=? AND user_id=? AND kind=? AND deleted_at IS NULL`, acc.ID, cat.ID, in.Amount, acc.Currency, in.OccurredOn, in.Note, id, uid, in.Kind)
	if err != nil {
		return 0, false, err
	}
	n, _ := res.RowsAffected()
	return id, n == 1, nil
}

// DeleteTx / RestoreTx — мягкое удаление и отмена.
func (s *Store) DeleteTx(ctx context.Context, uid, id int64) (bool, error) {
	return db.SoftDelete(ctx, s.DB, "transactions", uid, id)
}

// RestoreTx снимает пометку удаления.
func (s *Store) RestoreTx(ctx context.Context, uid, id int64) (bool, error) {
	return db.Restore(ctx, s.DB, "transactions", uid, id)
}

// Flows — сумма доходов минус расходов по каждому счёту пользователя за всё время.
func (s *Store) Flows(ctx context.Context, uid int64) (map[int64]int64, error) {
	// Движение по счёту: траты и доходы, переводы, платежи по кредитам, выданные и взятые долги, возвраты.
	rows, err := s.DB.QueryContext(ctx, `SELECT account_id, SUM(v) FROM (
		SELECT account_id, CASE kind WHEN 'income' THEN amount ELSE -amount END AS v
			FROM transactions WHERE user_id = ?1 AND deleted_at IS NULL
		UNION ALL SELECT from_account_id, -amount_from FROM transfers WHERE user_id = ?1 AND deleted_at IS NULL
		UNION ALL SELECT to_account_id, amount_to FROM transfers WHERE user_id = ?1 AND deleted_at IS NULL
		UNION ALL SELECT p.account_id, -p.amount FROM loan_payments p JOIN loans l ON l.id = p.loan_id
			WHERE p.user_id = ?1 AND p.account_id IS NOT NULL AND p.deleted_at IS NULL AND l.deleted_at IS NULL
		UNION ALL SELECT account_id, CASE direction WHEN 'they_owe_me' THEN -amount ELSE amount END
			FROM debts WHERE user_id = ?1 AND account_id IS NOT NULL AND deleted_at IS NULL
		UNION ALL SELECT r.account_id, CASE d.direction WHEN 'they_owe_me' THEN r.amount ELSE -r.amount END
			FROM debt_repayments r JOIN debts d ON d.id = r.debt_id
			WHERE r.user_id = ?1 AND r.account_id IS NOT NULL AND r.deleted_at IS NULL AND d.deleted_at IS NULL
	) GROUP BY account_id`, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	m := map[int64]int64{}
	for rows.Next() {
		var id, v int64
		if err := rows.Scan(&id, &v); err != nil {
			return nil, err
		}
		m[id] = v
	}
	return m, rows.Err()
}

// SetOpeningBalance меняет начальный остаток счёта.
func (s *Store) SetOpeningBalance(ctx context.Context, uid, id, v int64) (bool, error) {
	res, err := s.DB.ExecContext(ctx, `UPDATE accounts SET opening_balance = ? WHERE id = ? AND user_id = ?`, v, id, uid)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n == 1, nil
}

// SetBudget задаёт (или снимает, если v == nil) месячный бюджет категории.
func (s *Store) SetBudget(ctx context.Context, uid, id int64, v *int64) (bool, error) {
	var arg any
	if v != nil {
		arg = *v
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE categories SET monthly_budget = ? WHERE id = ? AND user_id = ?`, arg, id, uid)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n == 1, nil
}

// MonthsWithData — есть ли у пользователя хоть одна операция вида kind (для пустых состояний).
func (s *Store) HasAnyTx(ctx context.Context, uid int64, kind string) (bool, error) {
	var n int
	err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM transactions WHERE user_id = ? AND kind = ? AND deleted_at IS NULL`, uid, kind).Scan(&n)
	return n > 0, err
}

// sumMulti — сумма операций по валютам.
func sumMulti(ts []Tx) money.Multi {
	m := money.Multi{}
	for _, t := range ts {
		m.Add(t.Currency, t.Amount)
	}
	return m
}

// SetTxCategory переносит операцию в другую категорию того же вида (категория — этого же пользователя).
func (s *Store) SetTxCategory(ctx context.Context, uid, id, catID int64) (bool, error) {
	return affected(s.DB.ExecContext(ctx, `UPDATE transactions SET category_id = ? WHERE id = ? AND user_id = ? AND deleted_at IS NULL
		AND kind = (SELECT kind FROM categories WHERE id = ? AND user_id = ?)`, catID, id, uid, catID, uid))
}
