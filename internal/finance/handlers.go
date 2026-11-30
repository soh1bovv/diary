package finance

import (
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"diary/internal/money"
	"diary/internal/web"
)

// Handlers — HTTP-обработчики финансов.
type Handlers struct {
	Svc *Service
}

// Register подключает маршруты финансов.
func Register(s *web.Server, svc *Service) *Handlers {
	h := &Handlers{Svc: svc}
	s.Handle("GET /finance", func(c *web.Ctx) error { return c.Redirect("/finance/expenses") })
	s.Handle("GET /finance/expenses", h.expenses)
	s.Handle("GET /finance/expenses/new", h.txForm(Expense))
	s.Handle("GET /finance/expenses/day", h.dayCell)
	s.Handle("GET /finance/category/{id}", h.category)
	s.Handle("GET /finance/category/{id}/budget", h.budgetForm)
	s.Handle("POST /finance/category/{id}/budget", h.budgetSave)
	s.Handle("GET /finance/accounts/{id}/edit", h.accountForm)
	s.Handle("POST /finance/accounts/{id}", h.accountSave)
	s.Handle("POST /finance/tx", h.txSave)
	s.Handle("GET /finance/tx/{id}/edit", h.txEdit)
	s.Handle("POST /finance/tx/{id}", h.txSave)
	s.Handle("POST /finance/tx/{id}/delete", h.txDelete)
	s.Handle("POST /finance/tx/{id}/category/{cat}", h.txCategory)
	s.Handle("POST /finance/tx/{id}/restore", h.txRestore)
	return h
}

// ExpensesView — данные экрана «Расходы».
type ExpensesView struct {
	Month    time.Time
	Nav      web.MonthNav
	Days     bool
	Accounts []AccountBalance
	Txs      []Tx
	Total    money.Multi
	Matrix   Matrix
	Loc      *time.Location
	// Query — строка поиска: если задана, показываются траты за всё время, где она встречается.
	Query     string
	Found     int
	Truncated bool
	// AllCats — все категории расходов (для выбора категории прямо в таблице).
	AllCats []Category
	// Transfers — переводы между счетами за месяц (не траты).
	Transfers []Transfer
	// Budgets — категории с бюджетом и их расход за месяц.
	Budgets []CategoryWithBudget
}

// CatsFor — категории для выпадающего списка строки: активные плюс текущая, если она скрыта.
func (v ExpensesView) CatsFor(t Tx) []Category {
	var out []Category
	for _, c := range v.AllCats {
		if !c.Archived || c.ID == t.CategoryID {
			out = append(out, c)
		}
	}
	return out
}

func (h *Handlers) expenses(c *web.Ctx) error {
	ctx, uid := c.Context(), c.UID()
	m := c.Month()
	v := ExpensesView{Month: m, Days: c.R.URL.Query().Get("view") == "days", Nav: web.NewMonthNav("/finance/expenses", m, c.R.URL.Query()), Loc: h.Svc.Loc}
	var err error
	if v.Accounts, err = h.Svc.Balances(ctx, uid); err != nil {
		return err
	}
	if v.AllCats, err = h.Svc.Store.AllCategories(ctx, uid, Expense); err != nil {
		return err
	}
	v.Query = strings.TrimSpace(c.R.URL.Query().Get("q"))
	if v.Query != "" {
		v.Days = false
		all, err := h.Svc.Store.ListTx(ctx, uid, TxFilter{Kind: Expense, From: "0000-01-01", To: "9999-12-31"})
		if err != nil {
			return err
		}
		v.Txs = SearchTx(all, v.Query)
		v.Found = len(v.Txs)
		v.Total = sumMulti(v.Txs)
		if len(v.Txs) > SearchLimit {
			v.Txs, v.Truncated = v.Txs[:SearchLimit], true
		}
	} else if v.Txs, v.Total, err = h.Svc.MonthTx(ctx, uid, Expense, m); err != nil {
		return err
	}
	if v.Days {
		v.Matrix = BuildMatrix(v.Txs, v.AllCats, h.Svc.Loc)
	}
	if v.Query == "" {
		from, to := MonthRange(m)
		if v.Transfers, err = h.Svc.Store.Transfers(ctx, uid, from, to); err != nil {
			return err
		}
		if v.Budgets, err = h.Svc.MonthBudgets(ctx, uid, m); err != nil {
			return err
		}
	}
	return c.Page("finance/expenses", web.View{Title: "Расходы", Subtitle: "Траты по дням и категориям, счета", Active: "finance", Sub: "expenses", Data: v})
}

// DayCellView — окно «на что потрачено».
type DayCellView struct {
	Day      time.Time
	Category *Category
	Txs      []Tx
	Total    money.Multi
	Month    string
}

func (h *Handlers) dayCell(c *web.Ctx) error {
	ctx, uid := c.Context(), c.UID()
	day := ParseDate(c.R.URL.Query().Get("date"), h.Svc.Loc)
	if day.IsZero() {
		return web.ErrNotFound
	}
	cat, err := h.Svc.Store.Category(ctx, uid, c.QueryInt("cat"))
	if err != nil {
		return err
	}
	if cat == nil {
		return web.ErrNotFound
	}
	from, to := DayRange(day)
	ts, err := h.Svc.Store.ListTx(ctx, uid, TxFilter{Kind: Expense, From: from, To: to, CategoryID: cat.ID})
	if err != nil {
		return err
	}
	return c.Fragment("finance/daycell", DayCellView{Day: day, Category: cat, Txs: ts, Total: sumMulti(ts), Month: day.Format("2006-01")})
}

// CategoryView — страница категории.
type CategoryView struct {
	Category *Category
	Nav      web.MonthNav
	Query    string
	Month    time.Time
	Txs      []Tx
	Selected *Tx
	Budget   Budget
	Loc      *time.Location
}

func (h *Handlers) category(c *web.Ctx) error {
	ctx, uid := c.Context(), c.UID()
	id, err := c.ID()
	if err != nil {
		return err
	}
	cat, err := h.Svc.Store.Category(ctx, uid, id)
	if err != nil {
		return err
	}
	if cat == nil {
		return web.ErrNotFound
	}
	m := c.Month()
	from, to := MonthRange(m)
	ts, err := h.Svc.Store.ListTx(ctx, uid, TxFilter{Kind: cat.Kind, From: from, To: to, CategoryID: cat.ID})
	if err != nil {
		return err
	}
	budget := CategoryBudget(*cat, ts)
	q := strings.TrimSpace(c.R.URL.Query().Get("q"))
	if q != "" {
		// Поиск по записям категории за всё время; бюджет — по-прежнему за выбранный месяц.
		all, err := h.Svc.Store.ListTx(ctx, uid, TxFilter{Kind: cat.Kind, From: "0000-01-01", To: "9999-12-31", CategoryID: cat.ID})
		if err != nil {
			return err
		}
		ts = SearchTx(all, q)
		if len(ts) > SearchLimit {
			ts = ts[:SearchLimit]
		}
	}
	v := CategoryView{Category: cat, Month: m, Txs: ts, Budget: budget, Loc: h.Svc.Loc, Query: q,
		Nav: web.NewMonthNav("/finance/category/"+strconv.FormatInt(cat.ID, 10), m, c.R.URL.Query())}
	sel := c.QueryInt("tx")
	for i := range ts {
		if ts[i].ID == sel {
			v.Selected = &ts[i]
		}
	}
	if v.Selected == nil && len(ts) > 0 {
		v.Selected = &ts[0]
	}
	back := "/finance/expenses?month=" + m.Format("2006-01")
	parent := web.Link{Title: "Расходы", URL: back}
	sub := "expenses"
	if cat.Kind == Income {
		back = "/finance/income?month=" + m.Format("2006-01")
		parent = web.Link{Title: "Доходы", URL: back}
		sub = "income"
	}
	return c.Page("finance/category", web.View{Title: cat.Name, Active: "finance", Sub: sub,
		Back: &web.Link{Title: "Назад", URL: back}, Crumbs: []web.Link{parent, {Title: cat.Name}}, Data: v})
}

// TxFormView — форма траты или дохода.
type TxFormView struct {
	Kind       string
	Tx         *Tx
	Categories []Category
	Accounts   []Account
	Date       string
}

func (h *Handlers) txForm(kind string) web.HandlerFunc {
	return func(c *web.Ctx) error {
		return h.renderTxForm(c, kind, nil)
	}
}

func (h *Handlers) renderTxForm(c *web.Ctx, kind string, t *Tx) error {
	ctx, uid := c.Context(), c.UID()
	cats, err := h.Svc.Store.Categories(ctx, uid, kind)
	if err != nil {
		return err
	}
	accs, err := h.Svc.Store.Accounts(ctx, uid)
	if err != nil {
		return err
	}
	v := TxFormView{Kind: kind, Tx: t, Categories: cats, Accounts: accs}
	if t != nil {
		v.Date = t.OccurredOn
		// Скрытые категория и счёт записи остаются в выборе, чтобы правка их не теряла.
		if !hasCategory(cats, t.CategoryID) {
			if cat, err := h.Svc.Store.Category(ctx, uid, t.CategoryID); err == nil && cat != nil {
				v.Categories = append(v.Categories, *cat)
			}
		}
		if !hasAccount(accs, t.AccountID) {
			if acc, err := h.Svc.Store.Account(ctx, uid, t.AccountID); err == nil && acc != nil {
				v.Accounts = append(v.Accounts, *acc)
			}
		}
	}
	return c.Fragment("finance/txform", v)
}

func (h *Handlers) txEdit(c *web.Ctx) error {
	id, err := c.ID()
	if err != nil {
		return err
	}
	t, err := h.Svc.Store.GetTx(c.Context(), c.UID(), id)
	if err != nil {
		return err
	}
	if t == nil {
		return web.ErrNotFound
	}
	return h.renderTxForm(c, t.Kind, t)
}

func (h *Handlers) txSave(c *web.Ctx) error {
	ctx, uid := c.Context(), c.UID()
	var id int64
	kind := c.Form("kind")
	if c.R.PathValue("id") != "" {
		var err error
		if id, err = c.ID(); err != nil {
			return err
		}
		old, err := h.Svc.Store.GetTx(ctx, uid, id)
		if err != nil {
			return err
		}
		if old == nil {
			return web.ErrNotFound
		}
		kind = old.Kind
	}
	if kind != Expense && kind != Income {
		return c.Invalid("Неизвестный вид операции")
	}
	amount, okAmount := c.FormMoney("amount")
	catID := c.FormInt("category")
	if !okAmount && catID == 0 {
		return c.Invalid("Введите сумму и выберите категорию")
	}
	if !okAmount {
		return c.Invalid("Введите сумму больше нуля, например 1 250,50")
	}
	if catID == 0 {
		return c.Invalid("Выберите категорию")
	}
	date, ok := c.FormDate("date", h.Svc.today())
	if !ok {
		return c.Invalid("Неверная дата")
	}
	accID := c.FormInt("account")
	if accID == 0 {
		accs, err := h.Svc.Store.Accounts(ctx, uid)
		if err != nil {
			return err
		}
		if len(accs) == 0 {
			return c.Invalid("Нет ни одного счёта")
		}
		accID = accs[0].ID
	}
	note := c.Form("note")
	if utf8.RuneCountInString(note) > 2000 {
		return c.Invalid("Слишком длинная заметка")
	}
	_, found, err := h.Svc.Store.SaveTx(ctx, uid, id, TxInput{Kind: kind, AccountID: accID, CategoryID: catID, Amount: amount, OccurredOn: date.Format("2006-01-02"), Note: note})
	if err != nil {
		return err
	}
	if !found {
		return web.ErrNotFound
	}
	return c.Saved()
}

func (h *Handlers) txDelete(c *web.Ctx) error {
	id, err := c.ID()
	if err != nil {
		return err
	}
	ok, err := h.Svc.Store.DeleteTx(c.Context(), c.UID(), id)
	if err != nil {
		return err
	}
	if !ok {
		return web.ErrNotFound
	}
	return c.Deleted("/finance/tx/" + strconv.FormatInt(id, 10) + "/restore")
}

func (h *Handlers) txRestore(c *web.Ctx) error {
	id, err := c.ID()
	if err != nil {
		return err
	}
	ok, err := h.Svc.Store.RestoreTx(c.Context(), c.UID(), id)
	if err != nil {
		return err
	}
	if !ok {
		return web.ErrNotFound
	}
	return c.Reply(web.Result{Toast: "Запись восстановлена"})
}

func (s *Service) today() time.Time {
	now := time.Now()
	if s.Now != nil {
		now = s.Now()
	}
	now = now.In(s.Loc)
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, s.Loc)
}

func (h *Handlers) budgetForm(c *web.Ctx) error {
	id, err := c.ID()
	if err != nil {
		return err
	}
	cat, err := h.Svc.Store.Category(c.Context(), c.UID(), id)
	if err != nil {
		return err
	}
	if cat == nil {
		return web.ErrNotFound
	}
	return c.Fragment("finance/budgetform", cat)
}

func (h *Handlers) budgetSave(c *web.Ctx) error {
	id, err := c.ID()
	if err != nil {
		return err
	}
	var v *int64
	if c.Form("clear") == "" {
		n, ok := c.FormMoney("budget")
		if !ok {
			return c.Invalid("Введите бюджет больше нуля")
		}
		v = &n
	}
	ok, err := h.Svc.Store.SetBudget(c.Context(), c.UID(), id, v)
	if err != nil {
		return err
	}
	if !ok {
		return web.ErrNotFound
	}
	return c.Saved()
}

func trimMinus(s string) string {
	for _, p := range []string{"-", "−"} {
		if len(s) >= len(p) && s[:len(p)] == p {
			return s[len(p):]
		}
	}
	return s
}

// SearchLimit — сколько найденных трат показывать.
const SearchLimit = 300

// SearchTx отбирает операции, где запрос встречается в названии, заметке или категории (без учёта регистра).
func SearchTx(ts []Tx, q string) []Tx {
	q = strings.ToLower(strings.TrimSpace(q))
	if q == "" {
		return ts
	}
	var out []Tx
	for _, t := range ts {
		if strings.Contains(strings.ToLower(t.Note), q) || strings.Contains(strings.ToLower(t.CategoryName), q) || strings.Contains(strings.ToLower(t.AccountName), q) {
			out = append(out, t)
		}
	}
	return out
}

// txCategory меняет категорию операции прямо из таблицы; «Отменить» возвращает прежнюю.
func (h *Handlers) txCategory(c *web.Ctx) error {
	ctx, uid := c.Context(), c.UID()
	id, err := c.ID()
	if err != nil {
		return err
	}
	catID, err := c.PathInt("cat")
	if err != nil {
		return err
	}
	t, err := h.Svc.Store.GetTx(ctx, uid, id)
	if err != nil {
		return err
	}
	if t == nil {
		return web.ErrNotFound
	}
	if t.CategoryID == catID {
		return c.Reply(web.Result{})
	}
	ok, err := h.Svc.Store.SetTxCategory(ctx, uid, id, catID)
	if err != nil {
		return err
	}
	if !ok {
		return web.ErrNotFound
	}
	return c.Reply(web.Result{Toast: "Категория изменена", Undo: "/finance/tx/" + strconv.FormatInt(id, 10) + "/category/" + strconv.FormatInt(t.CategoryID, 10)})
}
