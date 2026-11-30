package month

import (
	"sort"
	"strings"
	"time"

	"diary/internal/contacts"
	"diary/internal/finance"
	"diary/internal/health"
	"diary/internal/money"
	"diary/internal/ru"
	"diary/internal/workouts"
)

// Виды событий для фильтр-чипов.
const (
	KindSpend    = "spend"    // траты и доходы
	KindFood     = "food"     // еда и вес
	KindContacts = "contacts" // новые контакты
	KindDebts    = "debts"    // долги и возвраты
	KindWorkouts = "workouts" // тренировки
)

// Filter — фильтр-чип ленты.
type Filter struct{ Kind, Name string }

// Filters — фильтр-чипы ленты в порядке макета (плюс «Тренировки»).
var Filters = []Filter{{"", "Все"}, {KindSpend, "Траты"}, {KindFood, "Еда"}, {KindWorkouts, "Тренировки"}, {KindContacts, "Контакты"}, {KindDebts, "Долги"}}

// Event — запись ленты месяца.
type Event struct {
	Day    time.Time
	Kind   string
	Label  string // «Траты», «Доходы», «Еда», «Вес», «Контакты», «Долги»
	Text   string
	Amount string
	Income bool   // сумма зелёным
	Note   string // «долг, в доходы не входит»
	order  int
}

// FeedInput — данные месяца для ленты.
type FeedInput struct {
	Loc        *time.Location
	Expenses   []finance.Tx
	Incomes    []finance.Tx
	Food       map[string][2]int64 // день → ккал, белок
	Steps      []health.DayValue
	Weights    []health.DayValue
	Contacts   []*contacts.Contact
	Debts      []finance.Debt // взятые/данные в этом месяце
	Repayments []finance.RepaymentEvent
	Workouts   []*workouts.Workout
}

func lowerFirst(s string) string {
	for i, r := range s {
		return strings.ToLower(string(r)) + s[i+len(string(r)):]
	}
	return s
}

// BuildFeed собирает ленту: новые сверху, внутри дня — еда, траты, вес, контакты, долги.
func BuildFeed(in FeedInput) []Event {
	var out []Event
	day := func(s string) time.Time { return finance.ParseDate(s, in.Loc) }
	steps := map[string]int64{}
	for _, s := range in.Steps {
		steps[s.Day] = s.Value
	}
	for d, t := range in.Food {
		text := "Съедено " + ru.Int(t[0]) + " ккал"
		if st, ok := steps[d]; ok {
			text += ", шагов " + ru.Int(st)
		}
		out = append(out, Event{Day: day(d), Kind: KindFood, Label: "Еда", Text: text, order: 0})
	}
	for _, t := range in.Expenses {
		text := t.CategoryName
		if title := t.Title(); title != t.CategoryName {
			text += ": " + lowerFirst(title)
		}
		out = append(out, Event{Day: day(t.OccurredOn), Kind: KindSpend, Label: "Траты", Text: text, Amount: money.Format(-t.Amount, t.Currency), order: 1})
	}
	for _, t := range in.Incomes {
		text := t.CategoryName
		if title := t.Title(); title != t.CategoryName {
			text += ": " + lowerFirst(title)
		}
		out = append(out, Event{Day: day(t.OccurredOn), Kind: KindSpend, Label: "Доходы", Text: text, Amount: money.Signed(t.Amount, t.Currency), Income: true, order: 1})
	}
	for _, w := range in.Weights {
		out = append(out, Event{Day: day(w.Day), Kind: KindFood, Label: "Вес", Text: "Взвешивание: " + health.KgText(w.Value) + " кг", order: 2})
	}
	for _, c := range in.Contacts {
		created, err := time.Parse(time.RFC3339, c.CreatedAt)
		if err != nil {
			continue
		}
		text := "Новый контакт: " + c.Name
		if c.HasNote() {
			l, _, _ := strings.Cut(c.Summary(), ",")
			text += ", " + lowerFirst(strings.TrimSpace(l))
		}
		lt := created.In(in.Loc)
		out = append(out, Event{Day: time.Date(lt.Year(), lt.Month(), lt.Day(), 0, 0, 0, 0, in.Loc), Kind: KindContacts, Label: "Контакты", Text: text, order: 3})
	}
	for _, d := range in.Debts {
		e := Event{Day: day(d.BorrowedOn), Kind: KindDebts, Label: "Долги", order: 4}
		if d.TheyOwe() {
			e.Text = d.ContactName + ": дали в долг " + money.Format(d.Amount, d.Currency)
			e.Amount = money.Format(-d.Amount, d.Currency)
			e.Note = "долг, в расходы не входит"
		} else {
			e.Text = d.ContactName + ": взяли в долг " + money.Format(d.Amount, d.Currency)
			e.Amount = money.Signed(d.Amount, d.Currency)
			e.Income = true
			e.Note = "долг, в доходы не входит"
		}
		out = append(out, e)
	}
	for _, r := range in.Repayments {
		e := Event{Day: day(r.PaidOn), Kind: KindDebts, Label: "Долги", order: 4}
		if r.Direction == finance.TheyOweMe {
			e.Text = r.ContactName + ": вернули " + money.Format(r.Amount, r.Currency)
		} else {
			e.Text = r.ContactName + ": вы вернули " + money.Format(r.Amount, r.Currency)
		}
		out = append(out, e)
	}
	for _, w := range in.Workouts {
		out = append(out, Event{Day: day(w.DoneOn), Kind: KindWorkouts, Label: "Тренировки", Text: "Тренировка: " + w.Name() + " · " + w.Summary(), order: 2})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].Day.Equal(out[j].Day) {
			return out[i].Day.After(out[j].Day)
		}
		return out[i].order < out[j].order
	})
	return out
}

// Count — сколько событий вида kind ("" — все).
func Count(evs []Event, kind string) int {
	if kind == "" {
		return len(evs)
	}
	n := 0
	for _, e := range evs {
		if e.Kind == kind {
			n++
		}
	}
	return n
}
