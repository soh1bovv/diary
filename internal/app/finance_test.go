package app

import (
	"net/url"
	"strings"
	"testing"
)

func TestExpensesHTTP(t *testing.T) {
	ta := newTestApp(t)
	a, _ := ta.signup(t, "Аня")
	b, _ := ta.signup(t, "Боря")

	if _, body := a.get("/finance/expenses?month=2026-11"); !strings.Contains(body, "В этом месяце данных нет") {
		t.Fatal("нет пустого состояния месяца")
	}
	var catID, accID string
	ta.DB.QueryRow(`SELECT c.id FROM categories c JOIN users u ON u.id = c.user_id WHERE u.name = 'Аня' AND c.name = 'Еда'`).Scan(&catID)
	ta.DB.QueryRow(`SELECT a.id FROM accounts a JOIN users u ON u.id = a.user_id WHERE u.name = 'Аня' AND a.name = 'Наличные'`).Scan(&accID)

	// Без суммы и категории — подсказка.
	if code, body := a.post("/finance/tx", url.Values{"kind": {"expense"}}); code != 422 || !strings.Contains(body, "Введите сумму и выберите категорию") {
		t.Fatalf("пустая форма: %d %s", code, body)
	}
	if code, body := a.post("/finance/tx", url.Values{"kind": {"expense"}, "amount": {"1 250,50"}, "category": {catID}, "account": {accID}, "date": {"2026-11-24"}, "note": {"Обед в столовой"}}); code != 200 {
		t.Fatalf("сохранение: %d %s", code, body)
	}
	_, body := a.get("/finance/expenses?month=2026-11")
	if !strings.Contains(body, "1 250,50 сом.") || !strings.Contains(body, "Обед в столовой") || !strings.Contains(body, "24 нояб.") {
		t.Fatal("трата не появилась в таблице")
	}
	if !strings.Contains(body, "Наличные −1 250,50 сом.") {
		t.Fatal("остаток счёта не пересчитан")
	}
	_, body = a.get("/finance/expenses?month=2026-11&view=days")
	if !strings.Contains(body, "/finance/expenses/day?date=2026-11-24&cat="+catID) {
		t.Fatal("в матрице нет ссылки на окно «на что потрачено»")
	}
	if _, body := a.get("/finance/expenses/day?date=2026-11-24&cat=" + catID); !strings.Contains(body, "Итого") || !strings.Contains(body, "Все траты категории") {
		t.Fatal("окно «на что потрачено»")
	}
	var txID string
	ta.DB.QueryRow(`SELECT id FROM transactions LIMIT 1`).Scan(&txID)
	if _, body := a.get("/finance/category/" + catID + "?month=2026-11&tx=" + txID); !strings.Contains(body, "Подробности") || !strings.Contains(body, "Задать бюджет") {
		t.Fatal("страница категории")
	}
	// Б не видит и не трогает.
	if _, body := b.get("/finance/expenses?month=2026-11"); strings.Contains(body, "Обед в столовой") {
		t.Fatal("Б видит трату А")
	}
	for _, p := range []string{"/finance/category/" + catID, "/finance/tx/" + txID + "/edit", "/finance/expenses/day?date=2026-11-24&cat=" + catID} {
		if code, _ := b.get(p); code != 404 {
			t.Fatalf("Б открыл %s: %d", p, code)
		}
	}
	if code, _ := b.post("/finance/tx/"+txID+"/delete", nil); code != 404 {
		t.Fatal("Б удалил трату А")
	}
	if code, _ := b.post("/finance/tx", url.Values{"kind": {"expense"}, "amount": {"5"}, "category": {catID}}); code != 404 {
		t.Fatalf("Б записал трату в категорию А: %d", code)
	}
	// Удаление и отмена.
	if code, body := a.post("/finance/tx/"+txID+"/delete", nil); code != 200 || !strings.Contains(body, "/restore") {
		t.Fatalf("удаление: %d %s", code, body)
	}
	if _, body := a.get("/finance/expenses?month=2026-11"); !strings.Contains(body, "В этом месяце данных нет") {
		t.Fatal("удалённая трата видна")
	}
	a.post("/finance/tx/"+txID+"/restore", nil)
	if _, body := a.get("/finance/expenses?month=2026-11"); !strings.Contains(body, "Обед в столовой") {
		t.Fatal("трата не вернулась")
	}
	// Бюджет: 1 000 сом. при тратах 1 250,50 — исчерпан, полоса оранжевая.
	a.post("/finance/category/"+catID+"/budget", url.Values{"budget": {"1000"}})
	if _, body := a.get("/finance/category/" + catID + "?month=2026-11"); !strings.Contains(body, "bar full") || !strings.Contains(body, "из 1 000 сом.") {
		t.Fatal("исчерпанный бюджет должен быть оранжевым")
	}
}

func TestStage3HTTP(t *testing.T) {
	ta := newTestApp(t)
	a, _ := ta.signup(t, "Аня")
	b, _ := ta.signup(t, "Боря")
	for _, p := range []string{"/finance/income", "/finance/subscriptions", "/finance/loans", "/finance/debts", "/finance/debts/new", "/finance/income/new", "/finance/deposits/new", "/finance/subscriptions/new", "/finance/loans/new"} {
		if code, _ := a.get(p); code != 200 {
			t.Errorf("%s: %d", p, code)
		}
	}
	// Без контактов форма долга предлагает сначала добавить контакт.
	if _, body := a.get("/finance/debts/new"); !strings.Contains(body, "Сначала добавьте контакт") {
		t.Fatal("форма долга без контактов")
	}
	if code, body := a.post("/finance/debts", url.Values{"direction": {"i_owe"}, "amount": {"300"}}); code != 422 || !strings.Contains(body, "привязан к контакту") {
		t.Fatalf("долг без контакта: %d %s", code, body)
	}
	a.post("/contacts", url.Values{"name": {"Рустам"}})
	cid := ta.firstContactID(t)
	if code, body := a.post("/finance/debts", url.Values{"contact": {cid}, "direction": {"i_owe"}, "amount": {"300"}, "borrowed": {"2026-11-20"}, "due": {"2026-11-30"}}); code != 200 {
		t.Fatalf("долг: %d %s", code, body)
	}
	_, body := a.get("/finance/debts")
	if !strings.Contains(body, "Рустам") || !strings.Contains(body, "Я вернул") || !strings.Contains(body, "до 30 ноября") {
		t.Fatal("долг не показан")
	}
	if _, card := a.get("/contacts/" + cid); !strings.Contains(card, "Вы должны: Рустам") {
		t.Fatal("долг не показан на карточке контакта")
	}
	var debtID string
	ta.DB.QueryRow(`SELECT id FROM debts`).Scan(&debtID)
	if code, body := a.post("/finance/debts/"+debtID+"/repayments", url.Values{"amount": {"500"}}); code != 422 || !strings.Contains(body, "больше остатка") {
		t.Fatalf("возврат больше долга: %d %s", code, body)
	}
	a.post("/finance/debts/"+debtID+"/repayments", url.Values{"amount": {"100"}})
	if _, body := a.get("/finance/debts"); !strings.Contains(body, "Возвращено 100 сом.") || !strings.Contains(body, "200 сом.") {
		t.Fatal("частичный возврат")
	}
	if code, body := a.post("/finance/debts/"+debtID+"/repayments", url.Values{"amount": {"200"}}); code != 200 || !strings.Contains(body, "Долг закрыт") {
		t.Fatalf("закрытие долга: %s", body)
	}
	if _, body := a.get("/finance/debts"); !strings.Contains(body, "Закрытые долги: 1") {
		t.Fatal("закрытый долг не ушёл из активных")
	}
	// Подписки: итог в заголовке равен сумме по таблице с пересчётом годовых.
	var acc string
	ta.DB.QueryRow(`SELECT a.id FROM accounts a JOIN users u ON u.id = a.user_id WHERE u.name = 'Аня' AND a.name = 'Карта'`).Scan(&acc)
	a.post("/finance/subscriptions", url.Values{"name": {"Музыка"}, "amount": {"39"}, "period": {"month"}, "next": {"2026-12-02"}, "account": {acc}})
	a.post("/finance/subscriptions", url.Values{"name": {"Облако для фото"}, "amount": {"300"}, "period": {"year"}, "next": {"2027-03-14"}, "account": {acc}})
	a.post("/finance/subscriptions", url.Values{"name": {"Мобильная связь"}, "amount": {"60"}, "period": {"month"}, "next": {"2026-12-01"}})
	if _, body := a.get("/finance/subscriptions"); !strings.Contains(body, "124 сом.") || !strings.Contains(body, "Годовые подписки пересчитаны на месяц") {
		t.Fatal("подписки в месяц")
	}
	// Кредит с уже выплаченной частью.
	a.post("/finance/loans", url.Values{"name": {"Потребительский кредит"}, "bank": {"Ориёнбонк"}, "initial": {"15 000"}, "payment": {"1 000"}, "day": {"15"}, "paid": {"6 000"}})
	if _, body := a.get("/finance/loans"); !strings.Contains(body, "9 000 сом.") || !strings.Contains(body, "40 %") {
		t.Fatal("остаток кредита")
	}
	// Депозит с банком «Другой».
	if code, body := a.post("/finance/deposits", url.Values{"bank": {"other"}, "bank_other": {"Мой банк"}, "amount": {"10 000"}, "rate": {"12"}, "term": {"12"}, "opened": {"2026-09-10"}}); code != 200 {
		t.Fatalf("депозит: %s", body)
	}
	if _, body := a.get("/finance/income"); !strings.Contains(body, "Мой банк") || !strings.Contains(body, "&#43;1\u00a0200\u00a0сом. к концу срока") || !strings.Contains(body, "12 % годовых") {
		t.Fatal("депозит не показан")
	}
	// Б не видит ничего из этого.
	for _, p := range []string{"/finance/debts", "/finance/subscriptions", "/finance/loans", "/finance/income"} {
		_, body := b.get(p)
		for _, s := range []string{"Рустам", "Музыка", "Потребительский", "Мой банк"} {
			if strings.Contains(body, s) {
				t.Fatalf("Б видит %q на %s", s, p)
			}
		}
	}
	if code, _ := b.get("/finance/debts/" + debtID + "/repay"); code != 404 {
		t.Fatal("Б открыл долг А")
	}
}

func TestHealthHTTP(t *testing.T) {
	ta := newTestApp(t)
	a, _ := ta.signup(t, "Аня")
	b, _ := ta.signup(t, "Боря")
	// Пустые данные: страница открывается и не падает.
	if code, body := a.get("/health"); code != 200 || !strings.Contains(body, "Пока нет записей о весе") {
		t.Fatalf("пустое здоровье: %d", code)
	}
	// Одна точка веса.
	if code, _ := a.post("/health/weight", url.Values{"kg": {"76,4"}}); code != 200 {
		t.Fatal("вес")
	}
	if _, body := a.get("/health"); !strings.Contains(body, "76,4 кг") || !strings.Contains(body, "одно взвешивание") {
		t.Fatal("одна точка веса")
	}
	if code, body := a.post("/health/food", url.Values{"kcal": {"80"}}); code != 422 || !strings.Contains(body, "блюда") {
		t.Fatalf("еда без названия: %s", body)
	}
	a.post("/health/profile", url.Values{"height": {"178"}, "fat": {"18"}, "activity": {"1550"}})
	a.post("/health/food", url.Values{"dish": {"Кофе с молоком"}, "kcal": {"80"}, "protein": {"3"}, "meal": {"breakfast"}, "favorite": {"1"}})
	_, body := a.get("/health")
	if !strings.Contains(body, "80 из 2 671 ккал") || !strings.Contains(body, "Кофе с молоком · 80 ккал") {
		t.Fatal("норма и избранное")
	}
	var foodID, favID string
	ta.DB.QueryRow(`SELECT id FROM food_entries`).Scan(&foodID)
	ta.DB.QueryRow(`SELECT id FROM favorite_foods`).Scan(&favID)
	if code, _ := a.post("/health/favorites/"+favID+"/add", nil); code != 200 {
		t.Fatal("добавление из избранного")
	}
	if _, body := a.get("/health"); !strings.Contains(body, "160 из 2 671 ккал") {
		t.Fatal("избранное не добавилось одним кликом")
	}
	if code, body := a.post("/health/food/"+foodID+"/delete", nil); code != 200 || !strings.Contains(body, "/health/food/"+foodID+"/restore") {
		t.Fatal("удаление еды")
	}
	if _, body := a.get("/health"); !strings.Contains(body, "80 из 2 671 ккал") {
		t.Fatal("удалённая еда учтена")
	}
	a.post("/health/food/"+foodID+"/restore", nil)
	// Б ничего не видит и не трогает.
	if _, body := b.get("/health"); strings.Contains(body, "Кофе с молоком") || strings.Contains(body, "76,4") {
		t.Fatal("Б видит здоровье А")
	}
	for _, p := range []string{"/health/food/" + foodID + "/delete", "/health/favorites/" + favID + "/add"} {
		if code, _ := b.post(p, nil); code != 404 {
			t.Fatalf("Б: %s → %d", p, code)
		}
	}
	if code, _ := b.get("/health/food/" + foodID + "/edit"); code != 404 {
		t.Fatal("Б открыл еду А")
	}
}
