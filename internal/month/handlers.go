package month

import (
	"html/template"
	"time"

	"diary/internal/contacts"
	"diary/internal/finance"
	"diary/internal/health"
	"diary/internal/money"
	"diary/internal/ru"
	"diary/internal/today"
	"diary/internal/web"
)

// Handlers — «Итоги месяца».
type Handlers struct {
	Today    *today.Service
	Contacts *contacts.Store
	Now      func() time.Time
}

// Register подключает маршрут.
func Register(s *web.Server, t *today.Service, cs *contacts.Store) *Handlers {
	h := &Handlers{Today: t, Contacts: cs, Now: s.Now}
	s.Handle("GET /month", h.page)
	return h
}

// FeedLimit — сколько записей ленты видно до «Показать ещё».
const FeedLimit = 5

// View — данные страницы.
type View struct {
	Month     time.Time
	Nav       web.MonthNav
	DataUpTo  time.Time // «данные по 24 ноября» для текущего месяца
	Empty     bool
	Summary   string
	Cur, Prev today.MonthNumbers
	PrevName  string // «октябрю»/«октябре» — в подписи используется предложный падеж месяца
	PrevPrep  string

	IncomePct, ExpensePct       int64 // изменение к прошлому месяцу, %
	HasIncomePct, HasExpensePct bool
	IncomeBar, ExpenseBar       int64 // ширина полос, %

	StepsDiff   int64
	HasStepDiff bool

	WeightChart    template.HTML
	WeightFirstDay time.Time
	WeightLastDay  time.Time
	ExpectedTenths int64 // ожидаемое по калориям изменение веса, десятые кг
	HasExpected    bool

	NewContacts int
	// Разделы, которые пользователь убрал в настройках.
	HideDebts, HideWorkouts bool
	TheyOwe                 money.Multi
	IOwe                    money.Multi

	Feed    []Event
	Filters []Filter
	Limit   int
}

func (h *Handlers) page(c *web.Ctx) error {
	ctx, uid := c.Context(), c.UID()
	now := web.DayOf(h.Now())
	m := c.Month()
	from, to := today.MonthBounds(m)
	prevM := from.AddDate(0, -1, 0)
	v := View{Month: from, Nav: web.NewMonthNav("/month", from, c.R.URL.Query()), Limit: FeedLimit,
		PrevPrep: ru.MonthPrep(prevM)}
	if !now.Before(from) && now.Before(to) {
		v.DataUpTo = now
	}
	var err error
	if v.Cur, err = h.Today.Numbers(ctx, uid, from, now); err != nil {
		return err
	}
	if v.Prev, err = h.Today.Numbers(ctx, uid, prevM, now); err != nil {
		return err
	}
	fin := h.Today.Finance

	// Лента.
	in := FeedInput{Loc: fin.Loc}
	if in.Expenses, _, err = fin.MonthTx(ctx, uid, finance.Expense, from); err != nil {
		return err
	}
	if in.Incomes, _, err = fin.MonthTx(ctx, uid, finance.Income, from); err != nil {
		return err
	}
	fs, ts := from.Format("2006-01-02"), to.Format("2006-01-02")
	if in.Food, err = h.Today.Health.Store.FoodTotals(ctx, uid, fs, ts); err != nil {
		return err
	}
	if in.Steps, err = h.Today.Health.Store.Steps(ctx, uid, fs, ts); err != nil {
		return err
	}
	in.Weights = v.Cur.Weight.Points
	if in.Contacts, err = h.Contacts.CreatedBetween(ctx, uid, from.UTC().Format(time.RFC3339), to.UTC().Format(time.RFC3339)); err != nil {
		return err
	}
	v.TheyOwe, v.IOwe = money.Multi{}, money.Multi{}
	v.HideDebts, v.HideWorkouts = c.Hidden("debts"), c.Hidden("workouts")
	if !v.HideDebts {
		debts, err := fin.Store.Debts(ctx, uid, 0)
		if err != nil {
			return err
		}
		g := finance.GroupDebts(debts)
		v.TheyOwe, v.IOwe = g.TheyOweTotal, g.IOweTotal
		for _, d := range debts {
			if d.BorrowedOn >= fs && d.BorrowedOn < ts {
				in.Debts = append(in.Debts, d)
			}
		}
		if in.Repayments, err = fin.Store.RepaymentsBetween(ctx, uid, fs, ts); err != nil {
			return err
		}
	}
	if !v.HideWorkouts && h.Today.Workouts != nil {
		if in.Workouts, err = h.Today.Workouts.List(ctx, uid, fs, ts); err != nil {
			return err
		}
	}
	var filters []Filter
	for _, f := range Filters {
		if (f.Kind == KindDebts && v.HideDebts) || (f.Kind == KindWorkouts && v.HideWorkouts) {
			continue
		}
		filters = append(filters, f)
	}
	v.Filters = filters
	v.Feed = BuildFeed(in)
	v.NewContacts = len(in.Contacts)
	v.Empty = v.Cur.Empty() && len(v.Feed) == 0

	// Деньги.
	inc, exp := v.Cur.Income.Get(money.TJS), v.Cur.Expense.Get(money.TJS)
	pinc, pexp := v.Prev.Income.Get(money.TJS), v.Prev.Expense.Get(money.TJS)
	if pinc > 0 {
		v.IncomePct, v.HasIncomePct = PctChange(inc, pinc), true
	}
	if pexp > 0 {
		v.ExpensePct, v.HasExpensePct = PctChange(exp, pexp), true
	}
	if mx := max(inc, exp); mx > 0 {
		v.IncomeBar, v.ExpenseBar = inc*100/mx, exp*100/mx
	}
	if v.Cur.HasSteps && v.Prev.HasSteps {
		v.StepsDiff, v.HasStepDiff = v.Cur.StepsAvg-v.Prev.StepsAvg, true
	}

	// Вес и питание.
	if pts := v.Cur.Weight.Points; len(pts) > 0 {
		v.WeightChart = health.LineChart(v.Cur.Weight.Values(), "Вес за месяц", true)
		v.WeightFirstDay = finance.ParseDate(pts[0].Day, fin.Loc)
		v.WeightLastDay = finance.ParseDate(pts[len(pts)-1].Day, fin.Loc)
	}
	if v.Cur.HasDeficit && v.Cur.HasWeight {
		days := int64(v.WeightLastDay.Sub(v.WeightFirstDay).Hours()/24 + 0.5)
		if days > 0 {
			// 7 700 ккал ≈ 1 кг жира.
			v.ExpectedTenths, v.HasExpected = -roundDiv(v.Cur.Deficit*days*10, 7700), true
		}
	}

	// Вывод.
	budgets, err := fin.MonthBudgets(ctx, uid, from)
	if err != nil {
		return err
	}
	f := Facts{PrevMonthPrep: v.PrevPrep, HasMoney: v.Cur.HasMoney, Income: inc, Expense: exp, HasPrevExpense: pexp > 0, PrevExpense: pexp,
		HasWeight: v.Cur.HasWeight, WeightDelta: v.Cur.Weight.Delta(),
		HasSteps: v.Cur.HasSteps, StepsAvg: v.Cur.StepsAvg, HasPrevSteps: v.Prev.HasSteps, PrevSteps: v.Prev.StepsAvg,
		HasMood: v.Cur.HasMood, Mood: v.Cur.Mood, HasPrevMood: v.Prev.HasMood, PrevMood: v.Prev.Mood}
	for _, b := range budgets {
		if b.Budget.Exhausted() {
			f.ExhaustedBudgets = append(f.ExhaustedBudgets, b.Name)
		}
	}
	v.Summary = Summary(f)
	return c.Page("month/page", web.View{Title: "Итоги месяца", Subtitle: "Что произошло за месяц: деньги, тело, контакты", Active: "month", QuickAdd: true, Data: v})
}

func roundDiv(a, b int64) int64 {
	if a >= 0 {
		return (a + b/2) / b
	}
	return -((-a + b/2) / b)
}
