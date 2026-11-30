package finance

import (
	"context"
	"sort"
	"strings"
	"time"

	"diary/internal/money"
)

// MonthRange — первый день месяца и первый день следующего (YYYY-MM-DD, конец не включается).
func MonthRange(m time.Time) (string, string) {
	first := time.Date(m.Year(), m.Month(), 1, 0, 0, 0, 0, m.Location())
	return first.Format("2006-01-02"), first.AddDate(0, 1, 0).Format("2006-01-02")
}

// DayRange — один день.
func DayRange(d time.Time) (string, string) {
	return d.Format("2006-01-02"), d.AddDate(0, 0, 1).Format("2006-01-02")
}

// ParseDate — YYYY-MM-DD в часовом поясе loc.
func ParseDate(s string, loc *time.Location) time.Time {
	t, err := time.ParseInLocation("2006-01-02", s, loc)
	if err != nil {
		return time.Time{}
	}
	return t
}

// Title — короткое название операции: первая строка заметки или имя категории.
func (t Tx) Title() string {
	if l, _, _ := strings.Cut(t.Note, "\n"); strings.TrimSpace(l) != "" {
		return strings.TrimSpace(l)
	}
	return t.CategoryName
}

// Details — заметка без первой строки.
func (t Tx) Details() string {
	_, rest, _ := strings.Cut(t.Note, "\n")
	return strings.TrimSpace(rest)
}

// Date — дата операции.
func (t Tx) Date(loc *time.Location) time.Time { return ParseDate(t.OccurredOn, loc) }

// Service — логика финансов поверх Store.
type Service struct {
	Store *Store
	Loc   *time.Location
	// Now — текущее время (подменяется в тестах); nil — time.Now.
	Now func() time.Time
}

// AccountBalance — счёт с текущим остатком.
type AccountBalance struct {
	Account
	Balance int64
}

// Label — «Карта 4 870 сом.»; для долларового счёта — только «320 $», как в макете.
func (a AccountBalance) Label() string {
	if a.Currency == money.USD {
		return money.Format(a.Balance, a.Currency)
	}
	return a.Name + " " + money.Format(a.Balance, a.Currency)
}

// Balances — остаток счёта = начальный + доходы − расходы.
func (s *Service) Balances(ctx context.Context, uid int64) ([]AccountBalance, error) {
	accs, err := s.Store.Accounts(ctx, uid)
	if err != nil {
		return nil, err
	}
	flows, err := s.Store.Flows(ctx, uid)
	if err != nil {
		return nil, err
	}
	out := make([]AccountBalance, len(accs))
	for i, a := range accs {
		out[i] = AccountBalance{Account: a, Balance: a.OpeningBalance + flows[a.ID]}
	}
	return out, nil
}

// MonthTx — операции вида kind за месяц и итог по валютам.
func (s *Service) MonthTx(ctx context.Context, uid int64, kind string, m time.Time) ([]Tx, money.Multi, error) {
	from, to := MonthRange(m)
	ts, err := s.Store.ListTx(ctx, uid, TxFilter{Kind: kind, From: from, To: to})
	if err != nil {
		return nil, nil, err
	}
	return ts, sumMulti(ts), nil
}

// DayTx — операции вида kind за день.
func (s *Service) DayTx(ctx context.Context, uid int64, kind string, d time.Time) ([]Tx, money.Multi, error) {
	from, to := DayRange(d)
	ts, err := s.Store.ListTx(ctx, uid, TxFilter{Kind: kind, From: from, To: to})
	if err != nil {
		return nil, nil, err
	}
	return ts, sumMulti(ts), nil
}

// Matrix — расходы «день × категория».
type Matrix struct {
	Categories []Category
	Rows       []MatrixRow
	Totals     []money.Multi // по категориям, в порядке Categories
	Total      money.Multi
}

// MatrixRow — один день.
type MatrixRow struct {
	Day   time.Time
	Cells []money.Multi // по категориям
	Total money.Multi
}

// BuildMatrix строит матрицу: строка — день с тратами (новые сверху), столбец — категория,
// в которой за месяц были траты (в порядке категорий пользователя).
func BuildMatrix(ts []Tx, cats []Category, loc *time.Location) Matrix {
	used := map[int64]bool{}
	for _, t := range ts {
		used[t.CategoryID] = true
	}
	var m Matrix
	idx := map[int64]int{}
	for _, c := range cats {
		if used[c.ID] {
			idx[c.ID] = len(m.Categories)
			m.Categories = append(m.Categories, c)
		}
	}
	m.Totals = make([]money.Multi, len(m.Categories))
	for i := range m.Totals {
		m.Totals[i] = money.Multi{}
	}
	m.Total = money.Multi{}
	byDay := map[string]*MatrixRow{}
	var days []string
	for _, t := range ts {
		i, ok := idx[t.CategoryID]
		if !ok {
			continue
		}
		r := byDay[t.OccurredOn]
		if r == nil {
			r = &MatrixRow{Day: ParseDate(t.OccurredOn, loc), Cells: make([]money.Multi, len(m.Categories)), Total: money.Multi{}}
			for j := range r.Cells {
				r.Cells[j] = money.Multi{}
			}
			byDay[t.OccurredOn] = r
			days = append(days, t.OccurredOn)
		}
		r.Cells[i].Add(t.Currency, t.Amount)
		r.Total.Add(t.Currency, t.Amount)
		m.Totals[i].Add(t.Currency, t.Amount)
		m.Total.Add(t.Currency, t.Amount)
	}
	sort.Sort(sort.Reverse(sort.StringSlice(days)))
	for _, d := range days {
		m.Rows = append(m.Rows, *byDay[d])
	}
	return m
}

// Budget — расход категории за месяц относительно бюджета (бюджет в сомони).
type Budget struct {
	Spent   int64 // сомони
	Limit   int64 // 0 — бюджет не задан
	HasUSD  bool
	SpentFX money.Multi
}

// Pct — процент использования бюджета (не больше 100).
func (b Budget) Pct() int64 {
	if b.Limit <= 0 {
		return 0
	}
	if b.Spent >= b.Limit {
		return 100
	}
	return b.Spent * 100 / b.Limit
}

// Exhausted — бюджет исчерпан на 100 % или больше.
func (b Budget) Exhausted() bool { return b.Limit > 0 && b.Spent >= b.Limit }

// CategoryBudget считает бюджет категории по её тратам.
func CategoryBudget(c Category, ts []Tx) Budget {
	b := Budget{SpentFX: sumMulti(ts)}
	b.Spent = b.SpentFX.Get(money.TJS)
	b.HasUSD = b.SpentFX.Get(money.USD) != 0
	if c.MonthlyBudget.Valid {
		b.Limit = c.MonthlyBudget.Int64
	}
	return b
}

// MonthBudgets — категории расходов с заданным бюджетом и их состояние за месяц.
func (s *Service) MonthBudgets(ctx context.Context, uid int64, m time.Time) ([]CategoryWithBudget, error) {
	cats, err := s.Store.AllCategories(ctx, uid, Expense)
	if err != nil {
		return nil, err
	}
	ts, _, err := s.MonthTx(ctx, uid, Expense, m)
	if err != nil {
		return nil, err
	}
	var out []CategoryWithBudget
	for _, c := range cats {
		if !c.MonthlyBudget.Valid {
			continue
		}
		var mine []Tx
		for _, t := range ts {
			if t.CategoryID == c.ID {
				mine = append(mine, t)
			}
		}
		out = append(out, CategoryWithBudget{Category: c, Budget: CategoryBudget(c, mine)})
	}
	return out, nil
}

// CategoryWithBudget — категория и её бюджет за месяц.
type CategoryWithBudget struct {
	Category
	Budget Budget
}

// BudgetWarnings — бюджеты, израсходованные на 80 % и больше (для «Сегодня»), сначала исчерпанные.
func BudgetWarnings(bs []CategoryWithBudget) []CategoryWithBudget {
	var out []CategoryWithBudget
	for _, b := range bs {
		if !b.Archived && b.Budget.Limit > 0 && b.Budget.Spent*100 >= b.Budget.Limit*80 {
			out = append(out, b)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Budget.Pct() > out[j].Budget.Pct() })
	return out
}
