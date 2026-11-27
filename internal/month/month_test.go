package month

import (
	"testing"
	"time"

	"diary/internal/contacts"
	"diary/internal/finance"
	"diary/internal/health"
	"diary/internal/money"
)

const nb = "\u00a0"

func TestSummaryRules(t *testing.T) {
	tests := []struct {
		name string
		f    Facts
		want string
	}{
		{"макет", Facts{PrevMonthPrep: "октябре", HasMoney: true, Income: 950000, Expense: 638000, HasWeight: true, WeightDelta: -1600,
			HasMood: true, Mood: 39, HasPrevMood: true, PrevMood: 36, HasSteps: true, StepsAvg: 7000},
			"Хороший месяц: вы в плюсе на 3" + nb + "120" + nb + "сом., вес снизился на 1,6 кг, самочувствие выше, чем в октябре."},
		{"минус и бюджет", Facts{PrevMonthPrep: "октябре", HasMoney: true, Income: 100000, Expense: 150000, ExhaustedBudgets: []string{"Еда"}},
			"Расходы больше доходов на 500" + nb + "сом., бюджет «Еда» исчерпан."},
		{"плюс, но бюджет исчерпан — без «Хороший месяц»", Facts{HasMoney: true, Income: 200, Expense: 100, ExhaustedBudgets: []string{"Еда", "Транспорт"}},
			"Вы в плюсе на 1" + nb + "сом., исчерпаны бюджеты: Еда, Транспорт."},
		{"нет доходов — сравнение расходов", Facts{PrevMonthPrep: "октябре", HasMoney: true, Expense: 92000, HasPrevExpense: true, PrevExpense: 100000},
			"Потрачено на 8 % меньше, чем в октябре."},
		{"расходы выросли", Facts{PrevMonthPrep: "мае", HasMoney: true, Expense: 110000, HasPrevExpense: true, PrevExpense: 100000},
			"Потрачено на 10 % больше, чем в мае."},
		{"вес вырос, самочувствие ниже", Facts{PrevMonthPrep: "октябре", HasWeight: true, WeightDelta: 800, HasMood: true, Mood: 30, HasPrevMood: true, PrevMood: 35},
			"Вес вырос на 0,8 кг, самочувствие ниже, чем в октябре."},
		{"вес почти не изменился, первое самочувствие", Facts{HasWeight: true, WeightDelta: 50, HasMood: true, Mood: 40},
			"Вес почти не изменился, среднее самочувствие 4,0 из 5."},
		{"только шаги", Facts{HasSteps: true, StepsAvg: 7321}, "В среднем 7" + nb + "321 шаг в день."},
		{"пусто", Facts{}, ""},
	}
	for _, tt := range tests {
		if got := Summary(tt.f); got != tt.want {
			t.Errorf("%s:\n got %q\nwant %q", tt.name, got, tt.want)
		}
	}
}

func TestPctChange(t *testing.T) {
	for _, tt := range []struct{ cur, prev, want int64 }{{950000, 913500, 4}, {638000, 693500, -8}, {100, 100, 0}, {5, 0, 0}, {150, 100, 50}} {
		if got := PctChange(tt.cur, tt.prev); got != tt.want {
			t.Errorf("PctChange(%d,%d)=%d", tt.cur, tt.prev, got)
		}
	}
}

func TestFeed(t *testing.T) {
	loc, _ := time.LoadLocation("Asia/Dushanbe")
	in := FeedInput{
		Loc:      loc,
		Expenses: []finance.Tx{{CategoryName: "Большие покупки", Note: "Клавиатура себе", Amount: 65000, Currency: money.TJS, OccurredOn: "2026-11-23"}},
		Incomes:  []finance.Tx{{CategoryName: "Зарплата", Amount: 900000, Currency: money.TJS, OccurredOn: "2026-11-05"}},
		Food:     map[string][2]int64{"2026-11-24": {1380, 74}},
		Steps:    []health.DayValue{{Day: "2026-11-24", Value: 6840}},
		Weights:  []health.DayValue{{Day: "2026-11-22", Value: 76400}},
		// 2026-11-19T20:30Z — в Душанбе уже 20 ноября.
		Contacts:   []*contacts.Contact{{Name: "Матвей", Description: "Адвокат", CreatedAt: "2026-11-19T20:30:00Z"}},
		Debts:      []finance.Debt{{ContactName: "Рустам", Direction: finance.IOwe, Amount: 30000, Currency: money.TJS, BorrowedOn: "2026-11-20"}},
		Repayments: []finance.RepaymentEvent{{PaidOn: "2026-11-21", Amount: 20000, Currency: money.TJS, Direction: finance.TheyOweMe, ContactName: "Миша"}},
	}
	evs := BuildFeed(in)
	want := []struct{ text, kind, day string }{
		{"Съедено 1" + nb + "380 ккал, шагов 6" + nb + "840", KindFood, "2026-11-24"},
		{"Большие покупки: клавиатура себе", KindSpend, "2026-11-23"},
		{"Взвешивание: 76,4 кг", KindFood, "2026-11-22"},
		{"Миша: вернули 200" + nb + "сом.", KindDebts, "2026-11-21"},
		{"Новый контакт: Матвей, адвокат", KindContacts, "2026-11-20"},
		{"Рустам: взяли в долг 300" + nb + "сом.", KindDebts, "2026-11-20"},
		{"Зарплата", KindSpend, "2026-11-05"},
	}
	if len(evs) != len(want) {
		t.Fatalf("событий %d, ожидалось %d", len(evs), len(want))
	}
	for i, w := range want {
		if evs[i].Text != w.text || evs[i].Kind != w.kind || evs[i].Day.Format("2006-01-02") != w.day {
			t.Errorf("%d: %q %s %s", i, evs[i].Text, evs[i].Kind, evs[i].Day.Format("2006-01-02"))
		}
	}
	if !evs[5].Income || evs[5].Note != "долг, в доходы не входит" {
		t.Error("долг подписан как не доход")
	}
	counts := map[string]int{"": 7, KindSpend: 2, KindFood: 2, KindContacts: 1, KindDebts: 2}
	for k, n := range counts {
		if got := Count(evs, k); got != n {
			t.Errorf("фильтр %q: %d, ожидалось %d", k, got, n)
		}
	}
}
