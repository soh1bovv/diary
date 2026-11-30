package finance

import (
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"diary/internal/money"
	"diary/internal/ru"
	"diary/internal/web"
)

// Banks — список банков для депозитов и кредитов; «Другой» вводится вручную.
var Banks = []string{"Алиф Банк", "Амонатбонк", "Арванд", "Душанбе Сити", "Ориёнбонк", "Спитамен Банк", "Халык Банк", "Эсхата"}

// RegisterMore подключает доходы, депозиты, подписки, кредиты и долги.
func (h *Handlers) RegisterMore(s *web.Server) {
	s.Handle("GET /finance/income", h.income)
	s.Handle("GET /finance/income/new", h.txForm(Income))

	s.Handle("GET /finance/deposits/new", h.depositForm)
	s.Handle("GET /finance/deposits/{id}", h.depositView)
	s.Handle("GET /finance/deposits/{id}/edit", h.depositForm)
	s.Handle("POST /finance/deposits", h.depositSave)
	s.Handle("POST /finance/deposits/{id}", h.depositSave)

	s.Handle("GET /finance/subscriptions", h.subscriptions)
	s.Handle("GET /finance/subscriptions/new", h.subForm)
	s.Handle("GET /finance/subscriptions/{id}/edit", h.subForm)
	s.Handle("POST /finance/subscriptions", h.subSave)
	s.Handle("POST /finance/subscriptions/{id}", h.subSave)
	s.Handle("GET /finance/subscriptions/{id}/pay", h.subPayForm)
	s.Handle("POST /finance/subscriptions/{id}/pay", h.subPay)
	s.Handle("GET /finance/transfers/new", h.transferForm)
	s.Handle("POST /finance/transfers", h.transferSave)

	s.Handle("GET /finance/loans", h.loans)
	s.Handle("GET /finance/loans/new", h.loanForm)
	s.Handle("GET /finance/loans/{id}", h.loanView)
	s.Handle("GET /finance/loans/{id}/edit", h.loanForm)
	s.Handle("POST /finance/loans", h.loanSave)
	s.Handle("POST /finance/loans/{id}", h.loanSave)
	s.Handle("POST /finance/loans/{id}/payments", h.loanPay)

	s.Handle("GET /finance/debts", h.debts)
	s.Handle("GET /finance/debts/new", h.debtForm)
	s.Handle("GET /finance/debts/{id}/edit", h.debtForm)
	s.Handle("GET /finance/debts/{id}/repay", h.repayForm)
	s.Handle("POST /finance/debts", h.debtSave)
	s.Handle("POST /finance/debts/{id}", h.debtSave)
	s.Handle("POST /finance/debts/{id}/repayments", h.repaySave)

	// Удаление и отмена — одинаковые для всех сущностей.
	for path, table := range map[string]string{
		"deposits": "deposits", "subscriptions": "subscriptions", "loans": "loans", "debts": "debts",
		"loan-payments": "loan_payments", "debt-repayments": "debt_repayments", "transfers": "transfers",
	} {
		path, table := path, table
		s.Handle("POST /finance/"+path+"/{id}/delete", func(c *web.Ctx) error {
			id, err := c.ID()
			if err != nil {
				return err
			}
			ok, err := h.Svc.Store.SoftDelete(c.Context(), table, c.UID(), id)
			if err != nil {
				return err
			}
			if !ok {
				return web.ErrNotFound
			}
			return c.Deleted("/finance/" + path + "/" + strconv.FormatInt(id, 10) + "/restore")
		})
		s.Handle("POST /finance/"+path+"/{id}/restore", func(c *web.Ctx) error {
			id, err := c.ID()
			if err != nil {
				return err
			}
			ok, err := h.Svc.Store.Restore(c.Context(), table, c.UID(), id)
			if err != nil {
				return err
			}
			if !ok {
				return web.ErrNotFound
			}
			return c.Reply(web.Result{Toast: "Запись восстановлена"})
		})
	}
}

func finView(title, sub string, data any) web.View {
	return web.View{Title: title, Active: "finance", Sub: sub,
		Back:   &web.Link{Title: "Назад", URL: "/finance/expenses"},
		Crumbs: []web.Link{{Title: "Финансы", URL: "/finance/expenses"}, {Title: title}}, Data: data}
}

// ---------- Доходы и депозиты ----------

// IncomeView — экран «Доходы».
type IncomeView struct {
	Month         time.Time
	Nav           web.MonthNav
	Txs           []Tx
	Total         money.Multi
	Deposits      []Deposit
	DepositsTotal money.Multi
	Loc           *time.Location
	Today         time.Time
	// Query — поиск по доходам за всё время.
	Query string
}

func (h *Handlers) income(c *web.Ctx) error {
	ctx, uid := c.Context(), c.UID()
	m := c.Month()
	v := IncomeView{Month: m, Nav: web.NewMonthNav("/finance/income", m, c.R.URL.Query()), Loc: h.Svc.Loc, Today: h.Svc.today()}
	var err error
	v.Query = strings.TrimSpace(c.R.URL.Query().Get("q"))
	if v.Query != "" {
		all, err := h.Svc.Store.ListTx(ctx, uid, TxFilter{Kind: Income, From: "0000-01-01", To: "9999-12-31"})
		if err != nil {
			return err
		}
		v.Txs = SearchTx(all, v.Query)
		v.Total = sumMulti(v.Txs)
		if len(v.Txs) > SearchLimit {
			v.Txs = v.Txs[:SearchLimit]
		}
	} else if v.Txs, v.Total, err = h.Svc.MonthTx(ctx, uid, Income, m); err != nil {
		return err
	}
	if v.Deposits, err = h.Svc.Store.Deposits(ctx, uid); err != nil {
		return err
	}
	v.DepositsTotal = DepositsTotal(v.Deposits)
	sub := "Заработок за месяц и ваши депозиты"
	if c.Hidden("deposits") {
		sub = "Заработок за месяц"
	}
	return c.Page("finance/income", web.View{Title: "Доходы", Subtitle: sub, Active: "finance", Sub: "income", Data: v})
}

// DepositFormView — форма депозита.
type DepositFormView struct {
	D       *Deposit
	Banks   []string
	IsOther bool
	Loc     *time.Location
}

func (h *Handlers) depositForm(c *web.Ctx) error {
	v := DepositFormView{Banks: Banks, Loc: h.Svc.Loc}
	if c.R.PathValue("id") != "" {
		id, err := c.ID()
		if err != nil {
			return err
		}
		if v.D, err = h.Svc.Store.Deposit(c.Context(), c.UID(), id); err != nil {
			return err
		}
		if v.D == nil {
			return web.ErrNotFound
		}
		v.IsOther = true
		for _, b := range Banks {
			if b == v.D.Bank {
				v.IsOther = false
			}
		}
	}
	return c.Fragment("finance/depositform", v)
}

func (h *Handlers) depositView(c *web.Ctx) error {
	id, err := c.ID()
	if err != nil {
		return err
	}
	d, err := h.Svc.Store.Deposit(c.Context(), c.UID(), id)
	if err != nil {
		return err
	}
	if d == nil {
		return web.ErrNotFound
	}
	return c.Fragment("finance/deposit", DepositFormView{D: d, Loc: h.Svc.Loc})
}

// bankFrom — банк из списка или ручное название при «Другой».
func bankFrom(c *web.Ctx) string {
	b := c.Form("bank")
	if b == "other" {
		return c.Form("bank_other")
	}
	return b
}

func (h *Handlers) depositSave(c *web.Ctx) error {
	id, err := optionalID(c)
	if err != nil {
		return err
	}
	d := Deposit{Bank: bankFrom(c), Currency: c.Form("currency"), OpenedOn: ""}
	var ok bool
	if d.Amount, ok = c.FormMoney("amount"); !ok {
		return c.Invalid("Введите сумму больше нуля")
	}
	if d.Bank == "" {
		return c.Invalid("Выберите банк или введите его название")
	}
	if !money.ValidCurrency(d.Currency) {
		d.Currency = money.TJS
	}
	rate, err := money.Parse(c.Form("rate"))
	if err != nil || rate > 100*100 {
		return c.Invalid("Введите ставку в процентах, например 12")
	}
	d.RateBP = rate
	d.TermMonths = c.FormInt("term")
	if d.TermMonths <= 0 || d.TermMonths > 600 {
		return c.Invalid("Введите срок в месяцах")
	}
	opened, okDate := c.FormDate("opened", h.Svc.today())
	if !okDate {
		return c.Invalid("Неверная дата")
	}
	d.OpenedOn = opened.Format("2006-01-02")
	found, err := h.Svc.Store.SaveDeposit(c.Context(), c.UID(), id, d)
	if err != nil {
		return err
	}
	if !found {
		return web.ErrNotFound
	}
	return c.Saved()
}

func optionalID(c *web.Ctx) (int64, error) {
	if c.R.PathValue("id") == "" {
		return 0, nil
	}
	return c.ID()
}

// ---------- Подписки ----------

// SubsView — экран «Подписки».
type SubsView struct {
	Subs    []Subscription
	Monthly money.Multi
	Today   time.Time
	HasYear bool
}

func (h *Handlers) subscriptions(c *web.Ctx) error {
	xs, err := h.Svc.Store.Subscriptions(c.Context(), c.UID())
	if err != nil {
		return err
	}
	v := SubsView{Subs: xs, Monthly: SubsMonthly(xs), Today: h.Svc.today()}
	for _, x := range xs {
		if x.Period == "year" {
			v.HasYear = true
		}
	}
	return c.Page("finance/subscriptions", finView("Подписки", "subscriptions", v))
}

// SubFormView — форма подписки.
type SubFormView struct {
	S        *Subscription
	Accounts []Account
}

func (h *Handlers) subForm(c *web.Ctx) error {
	accs, err := h.Svc.Store.Accounts(c.Context(), c.UID())
	if err != nil {
		return err
	}
	v := SubFormView{Accounts: accs}
	if c.R.PathValue("id") != "" {
		id, err := c.ID()
		if err != nil {
			return err
		}
		if v.S, err = h.Svc.Store.Subscription(c.Context(), c.UID(), id); err != nil {
			return err
		}
		if v.S == nil {
			return web.ErrNotFound
		}
	}
	return c.Fragment("finance/subform", v)
}

func (h *Handlers) subSave(c *web.Ctx) error {
	id, err := optionalID(c)
	if err != nil {
		return err
	}
	x := Subscription{Name: c.Form("name"), Period: c.Form("period"), AccountID: c.FormInt("account")}
	var ok bool
	if x.Name == "" {
		return c.Invalid("Введите название")
	}
	if utf8.RuneCountInString(x.Name) > 200 {
		return c.Invalid("Слишком длинное название")
	}
	if x.Amount, ok = c.FormMoney("amount"); !ok {
		return c.Invalid("Введите сумму больше нуля")
	}
	if x.Period != "month" && x.Period != "year" {
		return c.Invalid("Выберите период")
	}
	next, okDate := c.FormDate("next", time.Time{})
	if !okDate || next.IsZero() {
		return c.Invalid("Укажите дату следующего списания")
	}
	x.NextChargeOn = next.Format("2006-01-02")
	if x.AccountID == 0 {
		accs, err := h.Svc.Store.Accounts(c.Context(), c.UID())
		if err != nil || len(accs) == 0 {
			return err
		}
		x.AccountID = accs[0].ID
	}
	found, err := h.Svc.Store.SaveSubscription(c.Context(), c.UID(), id, x)
	if err != nil {
		return err
	}
	if !found {
		return web.ErrNotFound
	}
	return c.Saved()
}

// ---------- Кредиты ----------

// LoansView — экран «Кредиты».
type LoansView struct {
	Loans []Loan
	Today time.Time
}

func (h *Handlers) loans(c *web.Ctx) error {
	ls, err := h.Svc.Store.Loans(c.Context(), c.UID())
	if err != nil {
		return err
	}
	return c.Page("finance/loans", finView("Кредиты", "loans", LoansView{Loans: ls, Today: h.Svc.today()}))
}

// LoanFormView — форма и карточка кредита.
type LoanFormView struct {
	// Accounts — счета в сомони для «списать со счёта».
	Accounts []Account
	L        *Loan
	Banks    []string
	Other    bool
	Today    time.Time
	Loc      *time.Location
}

func (h *Handlers) loanGet(c *web.Ctx) (*Loan, error) {
	id, err := c.ID()
	if err != nil {
		return nil, err
	}
	l, err := h.Svc.Store.Loan(c.Context(), c.UID(), id)
	if err != nil {
		return nil, err
	}
	if l == nil {
		return nil, web.ErrNotFound
	}
	return l, nil
}

func (h *Handlers) loanForm(c *web.Ctx) error {
	v := LoanFormView{Banks: Banks}
	if c.R.PathValue("id") != "" {
		l, err := h.loanGet(c)
		if err != nil {
			return err
		}
		v.L = l
		v.Other = l.Bank != ""
		for _, b := range Banks {
			if b == l.Bank {
				v.Other = false
			}
		}
	}
	return c.Fragment("finance/loanform", v)
}

func (h *Handlers) loanView(c *web.Ctx) error {
	l, err := h.loanGet(c)
	if err != nil {
		return err
	}
	accs, err := h.AccountsIn(c, money.TJS)
	if err != nil {
		return err
	}
	return c.Fragment("finance/loan", LoanFormView{L: l, Today: h.Svc.today(), Loc: h.Svc.Loc, Accounts: accs})
}

func (h *Handlers) loanSave(c *web.Ctx) error {
	id, err := optionalID(c)
	if err != nil {
		return err
	}
	l := Loan{Name: c.Form("name"), Bank: bankFrom(c), PaymentDay: c.FormInt("day"), TermMonths: c.FormInt("term")}
	var ok bool
	if l.Name == "" {
		return c.Invalid("Введите название")
	}
	if l.InitialAmount, ok = c.FormMoney("initial"); !ok {
		return c.Invalid("Введите изначальную сумму")
	}
	if l.MonthlyPayment, ok = c.FormMoney("payment"); !ok {
		return c.Invalid("Введите платёж в месяц")
	}
	if r := c.Form("rate"); r != "" {
		if l.RateBP, err = money.Parse(r); err != nil || l.RateBP > 100*100 {
			return c.Invalid("Введите ставку в процентах, например 24")
		}
	}
	if l.TermMonths < 0 || l.TermMonths > 600 {
		return c.Invalid("Неверный срок")
	}
	if l.PaymentDay < 0 || l.PaymentDay > 31 {
		return c.Invalid("День платежа — число от 1 до 31")
	}
	var paid int64
	if id == 0 && c.Form("paid") != "" {
		if paid, err = money.Parse(c.Form("paid")); err != nil {
			return c.Invalid("Неверная сумма «Уже выплачено»")
		}
		if paid > l.InitialAmount {
			return c.Invalid("Выплачено больше изначальной суммы")
		}
	}
	found, err := h.Svc.Store.SaveLoan(c.Context(), c.UID(), id, l, paid, h.Svc.today().Format("2006-01-02"))
	if err != nil {
		return err
	}
	if !found {
		return web.ErrNotFound
	}
	return c.Saved()
}

func (h *Handlers) loanPay(c *web.Ctx) error {
	id, err := c.ID()
	if err != nil {
		return err
	}
	amount, ok := c.FormMoney("amount")
	if !ok {
		return c.Invalid("Введите сумму платежа")
	}
	date, okDate := c.FormDate("date", h.Svc.today())
	if !okDate {
		return c.Invalid("Неверная дата")
	}
	acc, msg := h.optAccount(c, "account", money.TJS)
	if msg != "" {
		return c.Invalid(msg)
	}
	pid, err := h.Svc.Store.AddLoanPayment(c.Context(), c.UID(), id, amount, date.Format("2006-01-02"), acc)
	if err != nil {
		return err
	}
	if pid == 0 {
		return web.ErrNotFound
	}
	return c.Reply(web.Result{Toast: "Платёж записан", Undo: "/finance/loan-payments/" + strconv.FormatInt(pid, 10) + "/delete"})
}

// ---------- Долги ----------

// DebtsView — экран «Долги».
type DebtsView struct {
	G   DebtGroups
	Loc *time.Location
}

func (h *Handlers) debts(c *web.Ctx) error {
	ds, err := h.Svc.Store.Debts(c.Context(), c.UID(), 0)
	if err != nil {
		return err
	}
	return c.Page("finance/debts", finView("Долги", "debts", DebtsView{G: GroupDebts(ds), Loc: h.Svc.Loc}))
}

// DebtFormView — форма долга.
type DebtFormView struct {
	Accounts []Account
	D        *Debt
	Contacts []ContactRef
	Preset   int64
}

// ContactRef — контакт для выбора в форме долга.
type ContactRef struct {
	ID   int64
	Name string
}

func (h *Handlers) contactRefs(c *web.Ctx) ([]ContactRef, error) {
	rows, err := h.Svc.Store.DB.QueryContext(c.Context(), `SELECT id, name FROM contacts WHERE user_id = ? AND deleted_at IS NULL ORDER BY name COLLATE NOCASE, id`, c.UID())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ContactRef
	for rows.Next() {
		var r ContactRef
		if err := rows.Scan(&r.ID, &r.Name); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (h *Handlers) debtGet(c *web.Ctx) (*Debt, error) {
	id, err := c.ID()
	if err != nil {
		return nil, err
	}
	d, err := h.Svc.Store.Debt(c.Context(), c.UID(), id)
	if err != nil {
		return nil, err
	}
	if d == nil {
		return nil, web.ErrNotFound
	}
	return d, nil
}

func (h *Handlers) debtForm(c *web.Ctx) error {
	refs, err := h.contactRefs(c)
	if err != nil {
		return err
	}
	v := DebtFormView{Contacts: refs, Preset: c.QueryInt("contact")}
	if c.R.PathValue("id") != "" {
		if v.D, err = h.debtGet(c); err != nil {
			return err
		}
	}
	if v.Accounts, err = h.Svc.Store.Accounts(c.Context(), c.UID()); err != nil {
		return err
	}
	return c.Fragment("finance/debtform", v)
}

func (h *Handlers) debtSave(c *web.Ctx) error {
	id, err := optionalID(c)
	if err != nil {
		return err
	}
	d := Debt{ContactID: c.FormInt("contact"), Direction: c.Form("direction"), Currency: c.Form("currency"), Note: c.Form("note")}
	if !money.ValidCurrency(d.Currency) {
		d.Currency = money.TJS
	}
	if acc, msg := h.optAccount(c, "account", d.Currency); msg != "" {
		return c.Invalid(msg)
	} else {
		d.AccountID = acc
	}
	var ok bool
	if d.ContactID == 0 {
		return c.Invalid("Выберите человека — долг всегда привязан к контакту")
	}
	if d.Direction != TheyOweMe && d.Direction != IOwe {
		return c.Invalid("Выберите, кто кому должен")
	}
	if d.Amount, ok = c.FormMoney("amount"); !ok {
		return c.Invalid("Введите сумму больше нуля")
	}
	if !money.ValidCurrency(d.Currency) {
		d.Currency = money.TJS
	}
	borrowed, okDate := c.FormDate("borrowed", h.Svc.today())
	if !okDate {
		return c.Invalid("Неверная дата")
	}
	d.BorrowedOn = borrowed.Format("2006-01-02")
	if due := c.Form("due"); due != "" {
		t, okDue := c.FormDate("due", time.Time{})
		if !okDue {
			return c.Invalid("Неверный срок")
		}
		d.DueOn = t.Format("2006-01-02")
	}
	if utf8.RuneCountInString(d.Note) > 2000 {
		return c.Invalid("Слишком длинная заметка")
	}
	found, err := h.Svc.Store.SaveDebt(c.Context(), c.UID(), id, d)
	if err != nil {
		return err
	}
	if !found {
		if id == 0 {
			return c.Invalid("Такого контакта нет")
		}
		return web.ErrNotFound
	}
	return c.Saved()
}

// RepayView — форма возврата.
type RepayView struct {
	Accounts []Account
	D        *Debt
	Loc      *time.Location
}

func (h *Handlers) repayForm(c *web.Ctx) error {
	d, err := h.debtGet(c)
	if err != nil {
		return err
	}
	accs, err := h.AccountsIn(c, d.Currency)
	if err != nil {
		return err
	}
	return c.Fragment("finance/repayform", RepayView{D: d, Loc: h.Svc.Loc, Accounts: accs})
}

func (h *Handlers) repaySave(c *web.Ctx) error {
	d, err := h.debtGet(c)
	if err != nil {
		return err
	}
	amount, ok := c.FormMoney("amount")
	if !ok {
		return c.Invalid("Введите сумму возврата")
	}
	if amount > d.Remaining() {
		return c.Invalid("Это больше остатка долга: " + money.Format(d.Remaining(), d.Currency))
	}
	date, okDate := c.FormDate("date", h.Svc.today())
	if !okDate {
		return c.Invalid("Неверная дата")
	}
	acc, msg := h.optAccount(c, "account", d.Currency)
	if msg != "" {
		return c.Invalid(msg)
	}
	rid, err := h.Svc.Store.AddRepayment(c.Context(), c.UID(), d.ID, amount, date.Format("2006-01-02"), acc)
	if err != nil {
		return err
	}
	if rid == 0 {
		return web.ErrNotFound
	}
	toast := "Записано"
	if amount == d.Remaining() {
		toast = "Долг закрыт"
	}
	return c.Reply(web.Result{Toast: toast, Undo: "/finance/debt-repayments/" + strconv.FormatInt(rid, 10) + "/delete"})
}

// ContactDebts — данные карточки «Долги» на странице контакта.
type ContactDebts struct {
	ContactID int64
	Name      string
	Active    []Debt
	Loc       *time.Location
}

// DebtsForContact — для карточки контакта.
func (h *Handlers) DebtsForContact(c *web.Ctx, contactID int64) (any, error) {
	ds, err := h.Svc.Store.Debts(c.Context(), c.UID(), contactID)
	if err != nil {
		return nil, err
	}
	v := ContactDebts{ContactID: contactID, Loc: h.Svc.Loc}
	for _, d := range ds {
		v.Name = d.ContactName
		if !d.Closed() {
			v.Active = append(v.Active, d)
		}
	}
	return v, nil
}

// SubPayView — окно «Оплачено».
type SubPayView struct {
	S          *Subscription
	Categories []Category
	Next       time.Time
	Today      time.Time
}

func (h *Handlers) subPayGet(c *web.Ctx) (*Subscription, error) {
	id, err := c.ID()
	if err != nil {
		return nil, err
	}
	x, err := h.Svc.Store.Subscription(c.Context(), c.UID(), id)
	if err != nil {
		return nil, err
	}
	if x == nil {
		return nil, web.ErrNotFound
	}
	return x, nil
}

func (h *Handlers) subPayForm(c *web.Ctx) error {
	x, err := h.subPayGet(c)
	if err != nil {
		return err
	}
	cats, err := h.Svc.Store.Categories(c.Context(), c.UID(), Expense)
	if err != nil {
		return err
	}
	today := h.Svc.today()
	return c.Fragment("finance/subpay", SubPayView{S: x, Categories: cats, Next: x.NextCharge(today), Today: today})
}

func (h *Handlers) subPay(c *web.Ctx) error {
	x, err := h.subPayGet(c)
	if err != nil {
		return err
	}
	cat := c.FormInt("category")
	if cat == 0 {
		return c.Invalid("Выберите категорию траты")
	}
	date, ok := c.FormDate("date", h.Svc.today())
	if !ok {
		return c.Invalid("Неверная дата")
	}
	next := NextAfterPayment(*x, h.Svc.today())
	txID, err := h.Svc.Store.PaySubscription(c.Context(), c.UID(), x.ID, cat, date.Format("2006-01-02"), next.Format("2006-01-02"))
	if err != nil {
		return err
	}
	if txID == 0 {
		return web.ErrNotFound
	}
	return c.Reply(web.Result{Toast: "Оплата записана в расходы, следующее списание — " + ru.DateLongYear(next, h.Svc.today().Year())})
}
