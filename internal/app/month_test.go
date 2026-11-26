package app

import (
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestMonthHTTP(t *testing.T) {
	ta := newTestApp(t)
	ta.Server.NowFunc = func() time.Time { return time.Date(2026, 11, 24, 10, 0, 0, 0, time.UTC) }
	a, _ := ta.signup(t, "Аня")
	b, _ := ta.signup(t, "Боря")
	if _, body := a.get("/month?month=2026-11"); !strings.Contains(body, "В этом месяце данных нет") || !strings.Contains(body, "Быстро добавить") {
		t.Fatal("пустой месяц")
	}
	var food, salary string
	ta.DB.QueryRow(`SELECT c.id FROM categories c JOIN users u ON u.id = c.user_id WHERE u.name='Аня' AND c.name='Еда'`).Scan(&food)
	ta.DB.QueryRow(`SELECT c.id FROM categories c JOIN users u ON u.id = c.user_id WHERE u.name='Аня' AND c.name='Зарплата'`).Scan(&salary)
	a.post("/finance/tx", url.Values{"kind": {"income"}, "amount": {"9 500"}, "category": {salary}, "date": {"2026-11-05"}})
	// Траты на границах месяца: 1 и 30 ноября входят, 31 октября и 1 декабря — нет.
	for _, d := range []string{"2026-11-01", "2026-11-30", "2026-10-31", "2026-12-01"} {
		a.post("/finance/tx", url.Values{"kind": {"expense"}, "amount": {"100"}, "category": {food}, "date": {d}, "note": {"Трата " + d}})
	}
	a.post("/health/weight", url.Values{"kg": {"78"}, "date": {"2026-11-01"}})
	a.post("/health/weight", url.Values{"kg": {"76,4"}, "date": {"2026-11-22"}})
	_, body := a.get("/month?month=2026-11")
	for _, s := range []string{"Хороший месяц: вы в плюсе на 9 300 сом.", "вес снизился на 1,6 кг", "данные по 24 ноября", "78,0 → 76,4", "Еда: трата 2026-11-01", "Еда: трата 2026-11-30"} {
		if !strings.Contains(body, s) {
			t.Errorf("нет %q", s)
		}
	}
	if strings.Contains(body, "трата 2026-10-31") || strings.Contains(body, "трата 2026-12-01") {
		t.Error("в ленту попали траты другого месяца")
	}
	// Числа в плитках совпадают с разделами: расходы ноября — 200 сом.
	if _, exp := a.get("/finance/expenses?month=2026-11"); !strings.Contains(exp, "200 сом.") || !strings.Contains(body, "200 сом.") {
		t.Error("расходы в итогах и в «Расходах» расходятся")
	}
	// Прошлый месяц — без «данные по».
	if _, oct := a.get("/month?month=2026-10"); strings.Contains(oct, "данные по") || !strings.Contains(oct, "Еда: трата 2026-10-31") {
		t.Error("октябрь")
	}
	if _, body := b.get("/month?month=2026-11"); !strings.Contains(body, "В этом месяце данных нет") {
		t.Error("Б видит итоги А")
	}
}
