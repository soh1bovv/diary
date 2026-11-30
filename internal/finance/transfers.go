package finance

import (
	"context"
	"database/sql"
	"strconv"
	"time"
	"unicode/utf8"

	"diary/internal/db"
	"diary/internal/money"
	"diary/internal/web"
)

func init() { db.RegisterSoftDelete("transfers") }

// Transfer — перевод между счетами (в том числе обмен валют). Не трата и не доход.
type Transfer struct {
	ID           int64
	FromID       int64
	FromName     string
	FromCurrency string
	ToID         int64
	ToName       string
	ToCurrency   string
	AmountFrom   int64
	AmountTo     int64
	OccurredOn   string
	Note         string
}

// Exchange — перевод с обменом валют.
func (t Transfer) Exchange() bool { return t.FromCurrency != t.ToCurrency }

// Date — дата перевода.
func (t Transfer) Date(loc *time.Location) time.Time { return ParseDate(t.OccurredOn, loc) }

// Transfers — переводы пользователя за [from, to), новые сверху.
func (s *Store) Transfers(ctx context.Context, uid int64, from, to string) ([]Transfer, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT t.id, t.from_account_id, af.name, af.currency, t.to_account_id, at.name, at.currency,
		t.amount_from, t.amount_to, t.occurred_on, t.note
		FROM transfers t JOIN accounts af ON af.id = t.from_account_id JOIN accounts at ON at.id = t.to_account_id
		WHERE t.user_id = ? AND t.deleted_at IS NULL AND t.occurred_on >= ? AND t.occurred_on < ? ORDER BY t.occurred_on DESC, t.id DESC`, uid, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Transfer
	for rows.Next() {
		var t Transfer
		if err := rows.Scan(&t.ID, &t.FromID, &t.FromName, &t.FromCurrency, &t.ToID, &t.ToName, &t.ToCurrency, &t.AmountFrom, &t.AmountTo, &t.OccurredOn, &t.Note); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// AddTransfer записывает перевод. Оба счёта должны принадлежать пользователю и различаться.
// Если валюты совпадают, приходит столько же, сколько списано.
func (s *Store) AddTransfer(ctx context.Context, uid int64, t Transfer) (int64, error) {
	from, err := s.Account(ctx, uid, t.FromID)
	if err != nil || from == nil {
		return 0, err
	}
	to, err := s.Account(ctx, uid, t.ToID)
	if err != nil || to == nil || to.ID == from.ID {
		return 0, err
	}
	if from.Currency == to.Currency {
		t.AmountTo = t.AmountFrom
	}
	res, err := s.DB.ExecContext(ctx, `INSERT INTO transfers(user_id, from_account_id, to_account_id, amount_from, amount_to, occurred_on, note, created_at)
		VALUES(?,?,?,?,?,?,?,?)`, uid, from.ID, to.ID, t.AmountFrom, t.AmountTo, t.OccurredOn, t.Note, db.Now())
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// ---------- Обработчики ----------

// TransferFormView — форма перевода.
type TransferFormView struct {
	Accounts []Account
}

func (h *Handlers) transferForm(c *web.Ctx) error {
	accs, err := h.Svc.Store.Accounts(c.Context(), c.UID())
	if err != nil {
		return err
	}
	return c.Fragment("finance/transferform", TransferFormView{Accounts: accs})
}

func (h *Handlers) transferSave(c *web.Ctx) error {
	ctx, uid := c.Context(), c.UID()
	t := Transfer{FromID: c.FormInt("from"), ToID: c.FormInt("to"), Note: c.Form("note")}
	if t.FromID == 0 || t.ToID == 0 {
		return c.Invalid("Выберите, откуда и куда перевести")
	}
	if t.FromID == t.ToID {
		return c.Invalid("Счета «откуда» и «куда» должны различаться")
	}
	var ok bool
	if t.AmountFrom, ok = c.FormMoney("amount"); !ok {
		return c.Invalid("Введите сумму больше нуля")
	}
	from, err := h.Svc.Store.Account(ctx, uid, t.FromID)
	if err != nil {
		return err
	}
	to, err := h.Svc.Store.Account(ctx, uid, t.ToID)
	if err != nil {
		return err
	}
	if from == nil || to == nil {
		return web.ErrNotFound
	}
	if from.Currency != to.Currency {
		if t.AmountTo, ok = c.FormMoney("amount_to"); !ok {
			return c.Invalid("При обмене валют укажите, сколько пришло на счёт «" + to.Name + "»")
		}
	}
	if utf8.RuneCountInString(t.Note) > 500 {
		return c.Invalid("Слишком длинная заметка")
	}
	date, okDate := c.FormDate("date", h.Svc.today())
	if !okDate {
		return c.Invalid("Неверная дата")
	}
	t.OccurredOn = date.Format("2006-01-02")
	id, err := h.Svc.Store.AddTransfer(ctx, uid, t)
	if err != nil {
		return err
	}
	if id == 0 {
		return web.ErrNotFound
	}
	return c.Reply(web.Result{Toast: "Перевод записан", Undo: "/finance/transfers/" + strconv.FormatInt(id, 10) + "/delete"})
}

// optAccount — счёт из поля формы, если выбран; проверяет владельца и валюту.
func (h *Handlers) optAccount(c *web.Ctx, field, currency string) (sql.NullInt64, string) {
	id := c.FormInt(field)
	if id == 0 {
		return sql.NullInt64{}, ""
	}
	a, err := h.Svc.Store.Account(c.Context(), c.UID(), id)
	if err != nil || a == nil {
		return sql.NullInt64{}, "Такого счёта нет"
	}
	if a.Currency != currency {
		return sql.NullInt64{}, "Счёт «" + a.Name + "» в другой валюте (" + money.Symbol(a.Currency) + ")"
	}
	return sql.NullInt64{Int64: id, Valid: true}, ""
}

// AccountsIn — счета пользователя в валюте cur (для выбора «списать со счёта»).
func (h *Handlers) AccountsIn(c *web.Ctx, cur string) ([]Account, error) {
	all, err := h.Svc.Store.Accounts(c.Context(), c.UID())
	if err != nil {
		return nil, err
	}
	var out []Account
	for _, a := range all {
		if a.Currency == cur {
			out = append(out, a)
		}
	}
	return out, nil
}
