package app

import (
	"context"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"
)

// balances — остатки счетов пользователя по названию (в минимальных единицах).
func (ta *testApp) balances(t *testing.T, user string) map[string]int64 {
	t.Helper()
	uid, _ := ta.userID(user)
	bs, err := ta.Finance.Balances(context.Background(), uid)
	if err != nil {
		t.Fatal(err)
	}
	m := map[string]int64{}
	for _, b := range bs {
		m[b.Name] = b.Balance
	}
	return m
}

func (ta *testApp) userID(name string) (int64, error) {
	var id int64
	err := ta.DB.QueryRow(`SELECT id FROM users WHERE name = ?`, name).Scan(&id)
	return id, err
}

func accID(t *testing.T, ta *testApp, user, name string) string {
	return idOf(t, ta, `SELECT a.id FROM accounts a JOIN users u ON u.id=a.user_id WHERE u.name=? AND a.name=?`, user, name)
}

func catID(t *testing.T, ta *testApp, user, name string) string {
	return idOf(t, ta, `SELECT c.id FROM categories c JOIN users u ON u.id=c.user_id WHERE u.name=? AND c.name=?`, user, name)
}

func TestTransfers(t *testing.T) {
	ta := newTestApp(t)
	ta.Server.NowFunc = func() time.Time { return time.Date(2026, 11, 24, 8, 0, 0, 0, time.UTC) }
	a, _ := ta.signup(t, "Аня")
	b, _ := ta.signup(t, "Боря")
	card, cash, usd := accID(t, ta, "Аня", "Карта"), accID(t, ta, "Аня", "Наличные"), accID(t, ta, "Аня", "Доллары")
	a.post("/finance/accounts/"+card, url.Values{"name": {"Карта"}, "opening": {"5000"}})
	a.post("/finance/accounts/"+usd, url.Values{"name": {"Доллары"}, "opening": {"300"}})

	if code, body := a.post("/finance/transfers", url.Values{"from": {card}, "to": {card}, "amount": {"10"}}); code != 422 || !strings.Contains(body, "различаться") {
		t.Fatalf("перевод на тот же счёт: %d %s", code, body)
	}
	code, body := a.post("/finance/transfers", url.Values{"from": {card}, "to": {cash}, "amount": {"1 000"}, "note": {"Снял в банкомате"}})
	if code != 200 || !strings.Contains(body, "Перевод записан") {
		t.Fatalf("перевод: %d %s", code, body)
	}
	bal := ta.balances(t, "Аня")
	if bal["Карта"] != 400000 || bal["Наличные"] != 100000 {
		t.Fatalf("остатки после перевода: %v", bal)
	}
	// Обмен валют: без суммы «пришло» не проходит.
	if code, body := a.post("/finance/transfers", url.Values{"from": {usd}, "to": {cash}, "amount": {"100"}}); code != 422 || !strings.Contains(body, "обмене валют") {
		t.Fatalf("обмен без суммы: %d %s", code, body)
	}
	a.post("/finance/transfers", url.Values{"from": {usd}, "to": {cash}, "amount": {"100"}, "amount_to": {"1 090"}})
	bal = ta.balances(t, "Аня")
	if bal["Доллары"] != 20000 || bal["Наличные"] != 209000 {
		t.Fatalf("остатки после обмена: %v", bal)
	}
	// Переводы не попадают в расходы, но видны на «Расходах».
	_, page := a.get("/finance/expenses?month=2026-11")
	if !strings.Contains(page, "В этом месяце данных нет") || !strings.Contains(page, "Переводы между счетами") || !strings.Contains(page, "Снял в банкомате") {
		t.Fatal("переводы на странице «Расходы»")
	}
	tr := idOf(t, ta, `SELECT id FROM transfers WHERE note = 'Снял в банкомате'`)
	// Чужие счета и переводы недоступны.
	if code, _ := b.post("/finance/transfers", url.Values{"from": {card}, "to": {cash}, "amount": {"1"}}); code != 404 {
		t.Fatal("Б перевёл со счёта А")
	}
	if code, _ := b.post("/finance/transfers/"+tr+"/delete", nil); code != 404 {
		t.Fatal("Б удалил перевод А")
	}
	// Удаление и отмена.
	a.post("/finance/transfers/"+tr+"/delete", nil)
	if ta.balances(t, "Аня")["Карта"] != 500000 {
		t.Fatal("удалённый перевод учитывается")
	}
	a.post("/finance/transfers/"+tr+"/restore", nil)
	if ta.balances(t, "Аня")["Карта"] != 400000 {
		t.Fatal("перевод не вернулся")
	}
}

func TestPaymentsMoveAccounts(t *testing.T) {
	ta := newTestApp(t)
	ta.Server.NowFunc = func() time.Time { return time.Date(2026, 11, 24, 8, 0, 0, 0, time.UTC) }
	a, _ := ta.signup(t, "Аня")
	b, _ := ta.signup(t, "Боря")
	card, usd := accID(t, ta, "Аня", "Карта"), accID(t, ta, "Аня", "Доллары")

	// Платёж по кредиту со счёта.
	a.post("/finance/loans", url.Values{"name": {"Кредит"}, "initial": {"5 000"}, "payment": {"400"}})
	loan := idOf(t, ta, `SELECT id FROM loans`)
	if _, body := a.get("/finance/loans/" + loan); !strings.Contains(body, "Списать со счёта") {
		t.Fatal("в платеже нет выбора счёта")
	}
	if code, body := a.post("/finance/loans/"+loan+"/payments", url.Values{"amount": {"400"}, "account": {usd}}); code != 422 || !strings.Contains(body, "другой валюте") {
		t.Fatalf("платёж с долларового счёта: %d %s", code, body)
	}
	a.post("/finance/loans/"+loan+"/payments", url.Values{"amount": {"400"}, "account": {card}})
	a.post("/finance/loans/"+loan+"/payments", url.Values{"amount": {"100"}}) // без счёта — остаток счёта не меняется
	if bal := ta.balances(t, "Аня"); bal["Карта"] != -40000 {
		t.Fatalf("платёж по кредиту не списан: %v", bal)
	}
	if _, exp := a.get("/finance/expenses?month=2026-11"); !strings.Contains(exp, "В этом месяце данных нет") {
		t.Fatal("платёж по кредиту попал в расходы")
	}
	// Долг: дали в долг со счёта, вернули на счёт.
	a.post("/contacts", url.Values{"name": {"Миша"}})
	cid := ta.firstContactID(t)
	a.post("/finance/debts", url.Values{"contact": {cid}, "direction": {"they_owe_me"}, "amount": {"500"}, "account": {card}})
	debt := idOf(t, ta, `SELECT id FROM debts`)
	if bal := ta.balances(t, "Аня"); bal["Карта"] != -90000 {
		t.Fatalf("выданный долг не списан: %v", bal)
	}
	a.post("/finance/debts/"+debt+"/repayments", url.Values{"amount": {"200"}, "account": {card}})
	if bal := ta.balances(t, "Аня"); bal["Карта"] != -70000 {
		t.Fatalf("возврат не пришёл на счёт: %v", bal)
	}
	// Подписка: «Оплачено» создаёт трату и сдвигает дату.
	a.post("/finance/subscriptions", url.Values{"name": {"Музыка"}, "amount": {"39"}, "period": {"month"}, "next": {"2026-12-02"}, "account": {card}})
	sub := idOf(t, ta, `SELECT id FROM subscriptions`)
	conn := catID(t, ta, "Аня", "Связь")
	if code, body := a.post("/finance/subscriptions/"+sub+"/pay", nil); code != 422 || !strings.Contains(body, "категорию") {
		t.Fatalf("оплата без категории: %d %s", code, body)
	}
	code, body := a.post("/finance/subscriptions/"+sub+"/pay", url.Values{"category": {conn}})
	if code != 200 || !strings.Contains(body, "2 января 2027") && !strings.Contains(body, "2 января 2027") {
		t.Fatalf("оплата подписки: %d %s", code, body)
	}
	if next := idOf(t, ta, `SELECT next_charge_on FROM subscriptions WHERE id=?`, sub); next != "2027-01-02" {
		t.Fatalf("следующее списание %s", next)
	}
	_, exp := a.get("/finance/expenses?month=2026-11")
	if !strings.Contains(exp, "Музыка") || !strings.Contains(exp, "39 сом.") {
		t.Fatal("оплата подписки не попала в расходы")
	}
	if _, form := a.get("/finance/subscriptions/" + sub + "/pay"); !regexp.MustCompile(`value="` + conn + `" checked`).MatchString(form) {
		t.Fatal("категория подписки не запомнилась")
	}
	// Б не платит за А.
	if code, _ := b.post("/finance/subscriptions/"+sub+"/pay", url.Values{"category": {catID(t, ta, "Боря", "Связь")}}); code != 404 {
		t.Fatal("Б оплатил подписку А")
	}
	if code, _ := b.post("/finance/loans/"+loan+"/payments", url.Values{"amount": {"1"}}); code != 404 {
		t.Fatal("Б записал платёж по кредиту А")
	}
}

func TestHealthLogEditDelete(t *testing.T) {
	ta := newTestApp(t)
	ta.Server.NowFunc = func() time.Time { return time.Date(2026, 11, 24, 8, 0, 0, 0, time.UTC) }
	a, _ := ta.signup(t, "Аня")
	b, _ := ta.signup(t, "Боря")
	a.post("/health/weight", url.Values{"kg": {"76,4"}, "date": {"2026-11-20"}})
	a.post("/health/steps", url.Values{"steps": {"6840"}, "date": {"2026-11-20"}})
	a.post("/today/mood", url.Values{"score": {"4"}})
	_, log := a.get("/health/log?month=2026-11")
	if !strings.Contains(log, "76,4 кг") || !strings.Contains(log, "6 840") || !strings.Contains(log, "4 из 5") {
		t.Fatal("страница записей")
	}
	w := idOf(t, ta, `SELECT id FROM weight_logs`)
	if _, form := a.get("/health/weight/" + w + "/edit"); !strings.Contains(form, `value="76,4"`) || !strings.Contains(form, `value="2026-11-20"`) {
		t.Fatal("форма правки веса не заполнена")
	}
	// Перенос на другую дату: старая запись пропадает.
	a.post("/health/weight", url.Values{"id": {w}, "kg": {"76,1"}, "date": {"2026-11-21"}})
	_, log = a.get("/health/log?month=2026-11")
	if strings.Contains(log, "76,4 кг") || !strings.Contains(log, "76,1 кг") || !strings.Contains(log, "21 ноября") {
		t.Fatal("правка веса с переносом даты")
	}
	w2 := idOf(t, ta, `SELECT id FROM weight_logs WHERE deleted_at IS NULL`)
	a.post("/health/weight/"+w2+"/delete", nil)
	if _, body := a.get("/health"); !strings.Contains(body, "Пока нет записей о весе") {
		t.Fatal("удалённый вес виден")
	}
	a.post("/health/weight/"+w2+"/restore", nil)
	if _, body := a.get("/health"); !strings.Contains(body, "76,1 кг") {
		t.Fatal("вес не вернулся")
	}
	// Повторная запись за удалённую дату просто оживляет её с новым значением.
	st := idOf(t, ta, `SELECT id FROM step_logs`)
	a.post("/health/steps/"+st+"/delete", nil)
	a.post("/health/steps", url.Values{"steps": {"7000"}, "date": {"2026-11-20"}})
	if _, log := a.get("/health/log?month=2026-11"); !strings.Contains(log, "7 000") {
		t.Fatal("запись шагов после удаления")
	}
	// Самочувствие снимается повторным нажатием и возвращается.
	code, body := a.post("/today/mood", url.Values{"score": {"0"}})
	if code != 200 || !strings.Contains(body, "Оценка снята") {
		t.Fatalf("снять оценку: %s", body)
	}
	if _, today := a.get("/today"); strings.Contains(today, `aria-pressed="true"`) {
		t.Fatal("оценка не снята")
	}
	mood := idOf(t, ta, `SELECT id FROM mood_logs`)
	a.post("/mood/"+mood+"/restore", nil)
	if _, today := a.get("/today"); !strings.Contains(today, `aria-pressed="true" aria-label="Самочувствие 4 из 5"`) {
		t.Fatal("оценка не вернулась")
	}
	// Б не трогает записи А.
	for _, p := range []string{"/health/weight/" + w2 + "/delete", "/health/steps/" + st + "/delete", "/mood/" + mood + "/delete"} {
		if code, _ := b.post(p, nil); code != 404 {
			t.Errorf("Б: %s", p)
		}
	}
	if code, _ := b.get("/health/weight/" + w2 + "/edit"); code != 404 {
		t.Error("Б открыл вес А")
	}
}

func TestWorkoutSetEditAndRepeat(t *testing.T) {
	ta := newTestApp(t)
	ta.Server.NowFunc = func() time.Time { return time.Date(2026, 11, 24, 8, 0, 0, 0, time.UTC) }
	a, _ := ta.signup(t, "Аня")
	b, _ := ta.signup(t, "Боря")
	_, body := a.post("/workouts", url.Values{"title": {"Грудь"}, "date": {"2026-11-20"}, "duration": {"50"}})
	wid := regexp.MustCompile(`/workouts/(\d+)`).FindStringSubmatch(body)[1]
	bench := idOf(t, ta, `SELECT e.id FROM exercises e JOIN users u ON u.id=e.user_id WHERE u.name='Аня' AND e.name='Жим лёжа'`)
	a.post("/workouts/"+wid+"/sets", url.Values{"exercise": {bench}, "sets": {"2"}, "reps": {"10"}, "weight": {"60"}})
	a.post("/workouts/"+wid+"/cardio", url.Values{"kind": {"Бег"}, "distance": {"3"}})
	set := idOf(t, ta, `SELECT id FROM workout_sets ORDER BY id LIMIT 1`)
	if _, form := a.get("/workout-sets/" + set + "/edit"); !strings.Contains(form, `value="10"`) || !strings.Contains(form, `value="60"`) {
		t.Fatal("форма правки подхода")
	}
	a.post("/workout-sets/"+set, url.Values{"reps": {"8"}, "weight": {"62,5"}})
	if _, page := a.get("/workouts/" + wid); !strings.Contains(page, "8 × 62,5 кг") {
		t.Fatal("подход не изменён")
	}
	// Повторить прошлую тренировку — на сегодня, со всеми подходами и кардио.
	code, body := a.post("/workouts/repeat-last", nil)
	m := regexp.MustCompile(`"redirect":"/workouts/(\d+)"`).FindStringSubmatch(body)
	if code != 200 || m == nil || m[1] == wid {
		t.Fatalf("повтор: %d %s", code, body)
	}
	_, page := a.get("/workouts/" + m[1])
	if !strings.Contains(page, "24 ноября") || !strings.Contains(page, "8 × 62,5 кг") || !strings.Contains(page, "10 × 60 кг") || !strings.Contains(page, "3,0 км") {
		t.Fatal("повторённая тренировка неполная")
	}
	// Б не правит и не повторяет чужое.
	if code, _ := b.post("/workout-sets/"+set, url.Values{"reps": {"1"}}); code != 404 {
		t.Fatal("Б изменил подход А")
	}
	if code, _ := b.post("/workouts/"+wid+"/repeat", nil); code != 404 {
		t.Fatal("Б повторил тренировку А")
	}
	if code, body := b.post("/workouts/repeat-last", nil); code != 422 || !strings.Contains(body, "Тренировок ещё нет") {
		t.Fatalf("Б повторил чужую последнюю: %d %s", code, body)
	}
}

func TestBudgetsSearchCategoryNav(t *testing.T) {
	ta := newTestApp(t)
	ta.Server.NowFunc = func() time.Time { return time.Date(2026, 11, 24, 8, 0, 0, 0, time.UTC) }
	a, _ := ta.signup(t, "Аня")
	food, fun, salary := catID(t, ta, "Аня", "Еда"), catID(t, ta, "Аня", "Развлечения"), catID(t, ta, "Аня", "Зарплата")
	a.post("/finance/category/"+food+"/budget", url.Values{"budget": {"1 000"}})
	a.post("/finance/category/"+fun+"/budget", url.Values{"budget": {"1 000"}})
	a.post("/finance/tx", url.Values{"kind": {"expense"}, "amount": {"850"}, "category": {food}, "note": {"Продукты"}})
	a.post("/finance/tx", url.Values{"kind": {"expense"}, "amount": {"500"}, "category": {fun}, "note": {"Кино"}})
	_, exp := a.get("/finance/expenses?month=2026-11")
	if !strings.Contains(exp, "Бюджеты за ноябрь 2026") || !strings.Contains(exp, "85 %") || !strings.Contains(exp, "50 %") {
		t.Fatal("обзор бюджетов на «Расходах»")
	}
	_, today := a.get("/today")
	if !strings.Contains(today, "Израсходовано 85 %") || strings.Contains(today, "Израсходовано 50 %") {
		t.Fatal("предупреждение о бюджете на «Сегодня» (только от 80 %)")
	}
	a.post("/finance/tx", url.Values{"kind": {"expense"}, "amount": {"200"}, "category": {food}})
	if _, today := a.get("/today"); !strings.Contains(today, "Бюджет исчерпан") {
		t.Fatal("исчерпанный бюджет")
	}
	// Поиск по доходам за всё время.
	a.post("/finance/tx", url.Values{"kind": {"income"}, "amount": {"9 000"}, "category": {salary}, "date": {"2026-10-05"}, "note": {"Зарплата за сентябрь"}})
	a.post("/finance/tx", url.Values{"kind": {"income"}, "amount": {"500"}, "category": {salary}, "date": {"2026-11-18"}, "note": {"Премия"}})
	_, inc := a.get("/finance/income?month=2026-11&q=" + url.QueryEscape("сентябрь"))
	if !strings.Contains(inc, "Зарплата за сентябрь") || strings.Contains(inc, "Премия") {
		t.Fatal("поиск по доходам")
	}
	// Страница категории: переключатель месяца и поиск по категории.
	_, cat := a.get("/finance/category/" + salary + "?month=2026-11")
	if !strings.Contains(cat, "/finance/category/"+salary+"?month=2026-10") || !strings.Contains(cat, "Премия") || strings.Contains(cat, "Зарплата за сентябрь") {
		t.Fatal("месяц на странице категории")
	}
	if _, cat := a.get("/finance/category/" + salary + "?month=2026-11&q=" + url.QueryEscape("зарплата за")); !strings.Contains(cat, "Зарплата за сентябрь") || !strings.Contains(cat, "Найдено: 1") {
		t.Fatal("поиск в категории за всё время")
	}
}
