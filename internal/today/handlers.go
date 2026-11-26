package today

import (
	"html/template"
	"math/rand/v2"
	"strconv"
	"time"

	"diary/internal/contacts"
	"diary/internal/finance"
	"diary/internal/health"
	"diary/internal/money"
	"diary/internal/ru"
	"diary/internal/web"
)

// Handlers — экран «Сегодня».
type Handlers struct {
	Svc      *Service
	Contacts *contacts.Store
	Now      func() time.Time
}

// Register подключает маршруты.
func Register(s *web.Server, svc *Service, cs *contacts.Store) *Handlers {
	h := &Handlers{Svc: svc, Contacts: cs, Now: s.Now}
	s.Handle("GET /today", h.page)
	s.Handle("POST /today/mood", h.mood)
	return h
}

// View — данные экрана.
type View struct {
	Today      time.Time
	Greeting   string
	Mood       int
	Scores     []int
	Spent      []finance.Tx
	SpentTotal money.Multi
	SpentMore  int
	Food       health.TodayFood
	Steps      int64
	HasSteps   bool
	StepsChart template.HTML
	Who        *contacts.Contact
	HasPeople  bool
	Numbers    MonthNumbers
}

const maxRows = 5

func (h *Handlers) page(c *web.Ctx) error {
	ctx, uid := c.Context(), c.UID()
	now := h.Now()
	today := web.DayOf(now)
	v := View{Today: today, Greeting: ru.Greeting(now), Scores: []int{1, 2, 3, 4, 5}}
	var err error
	if v.Mood, err = h.Svc.Store.Mood(ctx, uid, today.Format("2006-01-02")); err != nil {
		return err
	}
	if v.Spent, v.SpentTotal, err = h.Svc.Finance.DayTx(ctx, uid, finance.Expense, today); err != nil {
		return err
	}
	if len(v.Spent) > maxRows {
		v.SpentMore = len(v.Spent) - maxRows
		v.Spent = v.Spent[:maxRows]
	}
	if v.Food, err = h.Svc.Health.FoodToday(c, today); err != nil {
		return err
	}
	week, err := h.Svc.Health.StepsWeek(ctx, uid, today)
	if err != nil {
		return err
	}
	v.Steps, v.HasSteps = week.Last(), week.Has[len(week.Has)-1]
	if !week.Empty() {
		v.StepsChart = health.BarChart(health.StepBars(week), 0, "Шаги за неделю")
	}
	all, err := h.Contacts.List(ctx, uid)
	if err != nil {
		return err
	}
	v.HasPeople = len(all) > 0
	v.Who = contacts.PickForMemory(all, c.QueryInt("skip"), rand.New(rand.NewPCG(uint64(time.Now().UnixNano()), 11)))
	if v.Numbers, err = h.Svc.Numbers(ctx, uid, today, today); err != nil {
		return err
	}
	return c.Page("today/page", web.View{Title: "Сегодня", Subtitle: ru.DayTitle(today) + " · " + v.Greeting, Active: "today", QuickAdd: true, Data: v})
}

func (h *Handlers) mood(c *web.Ctx) error {
	score, err := strconv.Atoi(c.Form("score"))
	if err != nil || score < 1 || score > 5 {
		return c.Invalid("Оценка — число от 1 до 5")
	}
	if err := h.Svc.Store.SetMood(c.Context(), c.UID(), web.DayOf(h.Now()).Format("2006-01-02"), score); err != nil {
		return err
	}
	return c.Reply(web.Result{Toast: "Сохранено"})
}
