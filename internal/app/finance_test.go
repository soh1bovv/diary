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
