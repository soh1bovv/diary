package finance

import (
	"context"
	"database/sql"

	"diary/internal/db"
)

func init() {
	for _, t := range []string{"deposits", "subscriptions", "loans", "loan_payments", "debts", "debt_repayments"} {
		db.RegisterSoftDelete(t)
	}
}

// ---------- Депозиты ----------

// Deposit — вклад в банке.
type Deposit struct {
	ID         int64
	Bank       string
	Amount     int64
	Currency   string
	RateBP     int64
	TermMonths int64
	OpenedOn   string
}

// Deposits — неудалённые депозиты пользователя.
func (s *Store) Deposits(ctx context.Context, uid int64) ([]Deposit, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, bank, amount, currency, rate_bp, term_months, opened_on FROM deposits
		WHERE user_id = ? AND deleted_at IS NULL ORDER BY opened_on, id`, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Deposit
	for rows.Next() {
		var d Deposit
		if err := rows.Scan(&d.ID, &d.Bank, &d.Amount, &d.Currency, &d.RateBP, &d.TermMonths, &d.OpenedOn); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// Deposit — один депозит.
func (s *Store) Deposit(ctx context.Context, uid, id int64) (*Deposit, error) {
	var d Deposit
	err := s.DB.QueryRowContext(ctx, `SELECT id, bank, amount, currency, rate_bp, term_months, opened_on FROM deposits
		WHERE user_id = ? AND id = ? AND deleted_at IS NULL`, uid, id).Scan(&d.ID, &d.Bank, &d.Amount, &d.Currency, &d.RateBP, &d.TermMonths, &d.OpenedOn)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return &d, err
}

// SaveDeposit создаёт или обновляет депозит.
func (s *Store) SaveDeposit(ctx context.Context, uid, id int64, d Deposit) (bool, error) {
	if id == 0 {
		_, err := s.DB.ExecContext(ctx, `INSERT INTO deposits(user_id, bank, amount, currency, rate_bp, term_months, opened_on, created_at) VALUES(?,?,?,?,?,?,?,?)`,
			uid, d.Bank, d.Amount, d.Currency, d.RateBP, d.TermMonths, d.OpenedOn, db.Now())
		return err == nil, err
	}
	return affected(s.DB.ExecContext(ctx, `UPDATE deposits SET bank=?, amount=?, currency=?, rate_bp=?, term_months=?, opened_on=? WHERE id=? AND user_id=? AND deleted_at IS NULL`,
		d.Bank, d.Amount, d.Currency, d.RateBP, d.TermMonths, d.OpenedOn, id, uid))
}

func affected(res sql.Result, err error) (bool, error) {
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n == 1, nil
}

// ---------- Подписки ----------

// Subscription — регулярный платёж.
type Subscription struct {
	ID           int64
	Name         string
	Amount       int64
	Currency     string
	Period       string // month, year
	NextChargeOn string
	AccountID    int64
	AccountName  string
	CategoryID   sql.NullInt64 // категория трат для кнопки «Оплачено»
}

const subSelect = `SELECT s.id, s.name, s.amount, s.currency, s.period, s.next_charge_on, s.account_id, a.name, s.category_id
	FROM subscriptions s JOIN accounts a ON a.id = s.account_id`

func scanSubs(rows *sql.Rows, err error) ([]Subscription, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Subscription
	for rows.Next() {
		var x Subscription
		if err := rows.Scan(&x.ID, &x.Name, &x.Amount, &x.Currency, &x.Period, &x.NextChargeOn, &x.AccountID, &x.AccountName, &x.CategoryID); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// Subscriptions — подписки пользователя.
func (s *Store) Subscriptions(ctx context.Context, uid int64) ([]Subscription, error) {
	return scanSubs(s.DB.QueryContext(ctx, subSelect+` WHERE s.user_id = ? AND s.deleted_at IS NULL ORDER BY s.id`, uid))
}

// Subscription — одна подписка.
func (s *Store) Subscription(ctx context.Context, uid, id int64) (*Subscription, error) {
	xs, err := scanSubs(s.DB.QueryContext(ctx, subSelect+` WHERE s.user_id = ? AND s.id = ? AND s.deleted_at IS NULL`, uid, id))
	if err != nil || len(xs) == 0 {
		return nil, err
	}
	return &xs[0], nil
}

// SaveSubscription создаёт или обновляет подписку; валюта — из счёта.
func (s *Store) SaveSubscription(ctx context.Context, uid, id int64, x Subscription) (bool, error) {
	acc, err := s.Account(ctx, uid, x.AccountID)
	if err != nil || acc == nil {
		return false, err
	}
	if id == 0 {
		_, err := s.DB.ExecContext(ctx, `INSERT INTO subscriptions(user_id, name, amount, currency, period, next_charge_on, account_id, created_at) VALUES(?,?,?,?,?,?,?,?)`,
			uid, x.Name, x.Amount, acc.Currency, x.Period, x.NextChargeOn, acc.ID, db.Now())
		return err == nil, err
	}
	return affected(s.DB.ExecContext(ctx, `UPDATE subscriptions SET name=?, amount=?, currency=?, period=?, next_charge_on=?, account_id=? WHERE id=? AND user_id=? AND deleted_at IS NULL`,
		x.Name, x.Amount, acc.Currency, x.Period, x.NextChargeOn, acc.ID, id, uid))
}

// ---------- Кредиты ----------

// Loan — кредит или рассрочка (в сомони).
type Loan struct {
	ID             int64
	Name           string
	Bank           string
	InitialAmount  int64
	MonthlyPayment int64
	RateBP         int64
	TermMonths     int64
	PaymentDay     int64
	Paid           int64 // сумма платежей
	Payments       []LoanPayment
}

// LoanPayment — платёж по кредиту.
type LoanPayment struct {
	ID          int64
	PaidOn      string
	Amount      int64
	AccountName string // пусто — без списания со счёта
}

// Loans — кредиты пользователя с суммой платежей.
func (s *Store) Loans(ctx context.Context, uid int64) ([]Loan, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT l.id, l.name, l.bank, l.initial_amount, l.monthly_payment, l.rate_bp, l.term_months, l.payment_day,
		COALESCE((SELECT SUM(p.amount) FROM loan_payments p WHERE p.loan_id = l.id AND p.user_id = l.user_id AND p.deleted_at IS NULL), 0)
		FROM loans l WHERE l.user_id = ? AND l.deleted_at IS NULL ORDER BY l.id`, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Loan
	for rows.Next() {
		var l Loan
		if err := rows.Scan(&l.ID, &l.Name, &l.Bank, &l.InitialAmount, &l.MonthlyPayment, &l.RateBP, &l.TermMonths, &l.PaymentDay, &l.Paid); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// Loan — кредит с платежами.
func (s *Store) Loan(ctx context.Context, uid, id int64) (*Loan, error) {
	ls, err := s.Loans(ctx, uid)
	if err != nil {
		return nil, err
	}
	for i := range ls {
		if ls[i].ID != id {
			continue
		}
		l := &ls[i]
		rows, err := s.DB.QueryContext(ctx, `SELECT p.id, p.paid_on, p.amount, COALESCE(a.name, '') FROM loan_payments p LEFT JOIN accounts a ON a.id = p.account_id
			WHERE p.user_id = ? AND p.loan_id = ? AND p.deleted_at IS NULL ORDER BY p.paid_on DESC, p.id DESC`, uid, id)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var p LoanPayment
			if err := rows.Scan(&p.ID, &p.PaidOn, &p.Amount, &p.AccountName); err != nil {
				return nil, err
			}
			l.Payments = append(l.Payments, p)
		}
		return l, rows.Err()
	}
	return nil, nil
}

// SaveLoan создаёт или обновляет кредит. alreadyPaid > 0 при создании записывается первым платежом.
func (s *Store) SaveLoan(ctx context.Context, uid, id int64, l Loan, alreadyPaid int64, today string) (bool, error) {
	if id == 0 {
		tx, err := s.DB.BeginTx(ctx, nil)
		if err != nil {
			return false, err
		}
		defer tx.Rollback()
		res, err := tx.ExecContext(ctx, `INSERT INTO loans(user_id, name, bank, initial_amount, monthly_payment, rate_bp, term_months, payment_day, created_at) VALUES(?,?,?,?,?,?,?,?,?)`,
			uid, l.Name, l.Bank, l.InitialAmount, l.MonthlyPayment, l.RateBP, l.TermMonths, l.PaymentDay, db.Now())
		if err != nil {
			return false, err
		}
		lid, _ := res.LastInsertId()
		if alreadyPaid > 0 {
			if _, err := tx.ExecContext(ctx, `INSERT INTO loan_payments(user_id, loan_id, paid_on, amount, created_at) VALUES(?,?,?,?,?)`, uid, lid, today, alreadyPaid, db.Now()); err != nil {
				return false, err
			}
		}
		return true, tx.Commit()
	}
	return affected(s.DB.ExecContext(ctx, `UPDATE loans SET name=?, bank=?, initial_amount=?, monthly_payment=?, rate_bp=?, term_months=?, payment_day=? WHERE id=? AND user_id=? AND deleted_at IS NULL`,
		l.Name, l.Bank, l.InitialAmount, l.MonthlyPayment, l.RateBP, l.TermMonths, l.PaymentDay, id, uid))
}

// AddLoanPayment записывает платёж по кредиту пользователя.
func (s *Store) AddLoanPayment(ctx context.Context, uid, loanID, amount int64, paidOn string, account sql.NullInt64) (int64, error) {
	res, err := s.DB.ExecContext(ctx, `INSERT INTO loan_payments(user_id, loan_id, paid_on, amount, account_id, created_at)
		SELECT ?, id, ?, ?, ?, ? FROM loans WHERE id = ? AND user_id = ? AND deleted_at IS NULL`, uid, paidOn, amount, account, db.Now(), loanID, uid)
	if err != nil {
		return 0, err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return 0, nil
	}
	return res.LastInsertId()
}

// ---------- Долги ----------

// Debt — долг, всегда привязан к контакту.
type Debt struct {
	ID          int64
	ContactID   int64
	ContactName string
	Direction   string // they_owe_me, i_owe
	Amount      int64
	Currency    string
	BorrowedOn  string
	DueOn       string
	Note        string
	Repaid      int64
	Repayments  []Repayment
	AccountID   sql.NullInt64 // через какой счёт прошли деньги
}

// Repayment — частичный возврат долга.
type Repayment struct {
	ID     int64
	Amount int64
	PaidOn string
}

// Направления долга.
const (
	TheyOweMe = "they_owe_me"
	IOwe      = "i_owe"
)

const debtSelect = `SELECT d.id, d.contact_id, c.name, d.direction, d.amount, d.currency, d.borrowed_on, COALESCE(d.due_on, ''), d.note, d.account_id,
	COALESCE((SELECT SUM(r.amount) FROM debt_repayments r WHERE r.debt_id = d.id AND r.user_id = d.user_id AND r.deleted_at IS NULL), 0)
	FROM debts d JOIN contacts c ON c.id = d.contact_id`

func scanDebts(rows *sql.Rows, err error) ([]Debt, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Debt
	for rows.Next() {
		var d Debt
		if err := rows.Scan(&d.ID, &d.ContactID, &d.ContactName, &d.Direction, &d.Amount, &d.Currency, &d.BorrowedOn, &d.DueOn, &d.Note, &d.AccountID, &d.Repaid); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// Debts — все неудалённые долги пользователя (contactID != 0 — только одного человека).
func (s *Store) Debts(ctx context.Context, uid, contactID int64) ([]Debt, error) {
	q := debtSelect + ` WHERE d.user_id = ? AND d.deleted_at IS NULL`
	args := []any{uid}
	if contactID != 0 {
		q += ` AND d.contact_id = ?`
		args = append(args, contactID)
	}
	return scanDebts(s.DB.QueryContext(ctx, q+` ORDER BY d.borrowed_on, d.id`, args...))
}

// Debt — долг с историей возвратов.
func (s *Store) Debt(ctx context.Context, uid, id int64) (*Debt, error) {
	ds, err := scanDebts(s.DB.QueryContext(ctx, debtSelect+` WHERE d.user_id = ? AND d.id = ? AND d.deleted_at IS NULL`, uid, id))
	if err != nil || len(ds) == 0 {
		return nil, err
	}
	d := &ds[0]
	rows, err := s.DB.QueryContext(ctx, `SELECT id, amount, paid_on FROM debt_repayments WHERE user_id = ? AND debt_id = ? AND deleted_at IS NULL ORDER BY paid_on DESC, id DESC`, uid, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var r Repayment
		if err := rows.Scan(&r.ID, &r.Amount, &r.PaidOn); err != nil {
			return nil, err
		}
		d.Repayments = append(d.Repayments, r)
	}
	return d, rows.Err()
}

// SaveDebt создаёт или обновляет долг. Контакт должен принадлежать пользователю и не быть удалённым.
func (s *Store) SaveDebt(ctx context.Context, uid, id int64, d Debt) (bool, error) {
	var ok int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM contacts WHERE id = ? AND user_id = ? AND deleted_at IS NULL`, d.ContactID, uid).Scan(&ok); err != nil {
		return false, err
	}
	if ok != 1 {
		return false, nil
	}
	var due any
	if d.DueOn != "" {
		due = d.DueOn
	}
	if id == 0 {
		_, err := s.DB.ExecContext(ctx, `INSERT INTO debts(user_id, contact_id, direction, amount, currency, borrowed_on, due_on, note, account_id, created_at) VALUES(?,?,?,?,?,?,?,?,?,?)`,
			uid, d.ContactID, d.Direction, d.Amount, d.Currency, d.BorrowedOn, due, d.Note, d.AccountID, db.Now())
		return err == nil, err
	}
	return affected(s.DB.ExecContext(ctx, `UPDATE debts SET contact_id=?, direction=?, amount=?, currency=?, borrowed_on=?, due_on=?, note=?, account_id=? WHERE id=? AND user_id=? AND deleted_at IS NULL`,
		d.ContactID, d.Direction, d.Amount, d.Currency, d.BorrowedOn, due, d.Note, d.AccountID, id, uid))
}

// AddRepayment записывает возврат части долга.
func (s *Store) AddRepayment(ctx context.Context, uid, debtID, amount int64, paidOn string, account sql.NullInt64) (int64, error) {
	res, err := s.DB.ExecContext(ctx, `INSERT INTO debt_repayments(user_id, debt_id, amount, paid_on, account_id, created_at)
		SELECT ?, id, ?, ?, ?, ? FROM debts WHERE id = ? AND user_id = ? AND deleted_at IS NULL`, uid, amount, paidOn, account, db.Now(), debtID, uid)
	if err != nil {
		return 0, err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return 0, nil
	}
	return res.LastInsertId()
}

// RepaymentsBetween — возвраты долгов за период (для ленты месяца).
func (s *Store) RepaymentsBetween(ctx context.Context, uid int64, from, to string) ([]RepaymentEvent, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT r.paid_on, r.amount, d.currency, d.direction, c.name FROM debt_repayments r
		JOIN debts d ON d.id = r.debt_id JOIN contacts c ON c.id = d.contact_id
		WHERE r.user_id = ? AND r.deleted_at IS NULL AND d.deleted_at IS NULL AND r.paid_on >= ? AND r.paid_on < ? ORDER BY r.paid_on`, uid, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RepaymentEvent
	for rows.Next() {
		var e RepaymentEvent
		if err := rows.Scan(&e.PaidOn, &e.Amount, &e.Currency, &e.Direction, &e.ContactName); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// RepaymentEvent — возврат для ленты.
type RepaymentEvent struct {
	PaidOn      string
	Amount      int64
	Currency    string
	Direction   string
	ContactName string
}

// SoftDelete / Restore для сущностей этапа 3 (таблица из фиксированного списка).
func (s *Store) SoftDelete(ctx context.Context, table string, uid, id int64) (bool, error) {
	return db.SoftDelete(ctx, s.DB, table, uid, id)
}

// Restore снимает пометку удаления.
func (s *Store) Restore(ctx context.Context, table string, uid, id int64) (bool, error) {
	return db.Restore(ctx, s.DB, table, uid, id)
}

// PaySubscription записывает оплату подписки: трату в категории catID на счёт подписки с датой paidOn
// и сдвигает следующее списание на период вперёд. Всё в одной транзакции.
func (s *Store) PaySubscription(ctx context.Context, uid, id, catID int64, paidOn, nextOn string) (int64, error) {
	x, err := s.Subscription(ctx, uid, id)
	if err != nil || x == nil {
		return 0, err
	}
	cat, err := s.Category(ctx, uid, catID)
	if err != nil || cat == nil || cat.Kind != Expense {
		return 0, err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `INSERT INTO transactions(user_id, kind, account_id, category_id, amount, currency, occurred_on, note, created_at)
		SELECT ?, 'expense', a.id, ?, ?, a.currency, ?, ?, ? FROM accounts a WHERE a.id = ? AND a.user_id = ?`,
		uid, cat.ID, x.Amount, paidOn, x.Name, db.Now(), x.AccountID, uid)
	if err != nil {
		return 0, err
	}
	txID, _ := res.LastInsertId()
	if _, err := tx.ExecContext(ctx, `UPDATE subscriptions SET next_charge_on = ?, category_id = ? WHERE id = ? AND user_id = ?`, nextOn, cat.ID, id, uid); err != nil {
		return 0, err
	}
	return txID, tx.Commit()
}
