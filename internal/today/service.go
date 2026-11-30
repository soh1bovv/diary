package today

import (
	"context"
	"time"

	"diary/internal/finance"
	"diary/internal/health"
	"diary/internal/money"
	"diary/internal/workouts"
)

// Service собирает данные из модулей.
type Service struct {
	Store   *Store
	Finance *finance.Service
	Health  *health.Service
	// Workouts — тренировки (nil — модуль не подключён).
	Workouts *workouts.Store
}

// MonthNumbers — ключевые числа месяца (для «Сегодня» и «Итогов месяца»).
type MonthNumbers struct {
	Month    time.Time
	Income   money.Multi
	Expense  money.Multi
	Balance  int64 // доходы − расходы, сомони
	HasMoney bool

	Deficit    int64 // ккал в день; > 0 — едите меньше, чем тратите
	HasDeficit bool
	FoodDays   int64

	Weight    health.WeightSeries
	HasWeight bool // два и больше взвешиваний

	StepsAvg int64
	HasSteps bool

	Mood    int64 // в десятых
	HasMood bool

	Training    workouts.MonthStats
	HasTraining bool
}

// Empty — за месяц нет никаких данных.
func (n MonthNumbers) Empty() bool {
	return !n.HasMoney && !n.HasDeficit && len(n.Weight.Points) == 0 && !n.HasSteps && !n.HasMood && n.FoodDays == 0 && !n.HasTraining
}

// MonthBounds — первый день месяца и первый день следующего.
func MonthBounds(m time.Time) (time.Time, time.Time) {
	first := time.Date(m.Year(), m.Month(), 1, 0, 0, 0, 0, m.Location())
	return first, first.AddDate(0, 1, 0)
}

// Numbers считает «Месяц в цифрах».
func (s *Service) Numbers(ctx context.Context, uid int64, m, today time.Time) (MonthNumbers, error) {
	from, to := MonthBounds(m)
	n := MonthNumbers{Month: from}
	var err error
	if _, n.Income, err = s.Finance.MonthTx(ctx, uid, finance.Income, from); err != nil {
		return n, err
	}
	if _, n.Expense, err = s.Finance.MonthTx(ctx, uid, finance.Expense, from); err != nil {
		return n, err
	}
	n.HasMoney = !n.Income.IsZero() || !n.Expense.IsZero()
	n.Balance = n.Income.Get(money.TJS) - n.Expense.Get(money.TJS)
	if n.Deficit, n.HasDeficit, err = s.Health.Deficit(ctx, uid, from, to, today); err != nil {
		return n, err
	}
	totals, err := s.Health.Store.FoodTotals(ctx, uid, from.Format("2006-01-02"), to.Format("2006-01-02"))
	if err != nil {
		return n, err
	}
	n.FoodDays = int64(len(totals))
	if n.Weight, err = s.Health.WeightBetween(ctx, uid, from, to); err != nil {
		return n, err
	}
	n.HasWeight = len(n.Weight.Points) >= 2
	steps, err := s.Health.Store.Steps(ctx, uid, from.Format("2006-01-02"), to.Format("2006-01-02"))
	if err != nil {
		return n, err
	}
	if len(steps) > 0 {
		var sum int64
		for _, st := range steps {
			sum += st.Value
		}
		n.StepsAvg = (sum + int64(len(steps))/2) / int64(len(steps))
		n.HasSteps = true
	}
	if n.Mood, n.HasMood, err = s.Store.MoodAvg(ctx, uid, from.Format("2006-01-02"), to.Format("2006-01-02")); err != nil {
		return n, err
	}
	if s.Workouts != nil {
		ws, err := s.Workouts.List(ctx, uid, from.Format("2006-01-02"), to.Format("2006-01-02"))
		if err != nil {
			return n, err
		}
		n.Training = workouts.Stats(ws)
		n.HasTraining = n.Training.Count > 0
	}
	return n, nil
}
