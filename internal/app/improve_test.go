package app

import (
	"net/url"
	"strings"
	"testing"
)

func idOf(t *testing.T, ta *testApp, q string, args ...any) string {
	t.Helper()
	var id string
	if err := ta.DB.QueryRow(q, args...).Scan(&id); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
	return id
}

func TestCategoriesAndAccounts(t *testing.T) {
	ta := newTestApp(t)
	a, _ := ta.signup(t, "Аня")
	b, _ := ta.signup(t, "Боря")
	if code, body := a.get("/finance/settings"); code != 200 || !strings.Contains(body, "Категории расходов") || !strings.Contains(body, "Добавить счёт") {
		t.Fatal("экран «Категории и счета»")
	}
	// Новая категория, дубль без учёта регистра не проходит.
	if code, body := a.post("/finance/categories", url.Values{"kind": {"expense"}, "name": {"Кафе"}, "budget": {"800"}}); code != 200 {
		t.Fatalf("категория: %s", body)
	}
	if code, body := a.post("/finance/categories", url.Values{"kind": {"expense"}, "name": {"кафе"}}); code != 422 || !strings.Contains(body, "уже есть") {
		t.Fatalf("дубль категории: %d %s", code, body)
	}
	cafe := idOf(t, ta, `SELECT c.id FROM categories c JOIN users u ON u.id=c.user_id WHERE u.name='Аня' AND c.name='Кафе'`)
	a.post("/finance/categories/"+cafe, url.Values{"name": {"Кафе и рестораны"}, "budget": {"900"}})
	if _, body := a.get("/finance/settings"); !strings.Contains(body, "Кафе и рестораны") || !strings.Contains(body, "бюджет 900 сом.") {
		t.Fatal("переименование и бюджет")
	}
	// Новый счёт в долларах.
	if code, body := a.post("/finance/accounts", url.Values{"name": {"Карта Алиф"}, "currency": {"USD"}, "opening": {"50"}}); code != 200 {
		t.Fatalf("счёт: %s", body)
	}
	alif := idOf(t, ta, `SELECT a.id FROM accounts a JOIN users u ON u.id=a.user_id WHERE u.name='Аня' AND a.name='Карта Алиф'`)
	if _, body := a.get("/finance/expenses"); !strings.Contains(body, "50 $") {
		t.Fatal("новый счёт не виден в таблетках")
	}
	// Трата в новой категории, затем категорию и счёт скрываем.
	a.post("/finance/tx", url.Values{"kind": {"expense"}, "amount": {"12"}, "category": {cafe}, "account": {alif}, "date": {"2026-11-20"}, "note": {"Кофе"}})
	txID := idOf(t, ta, `SELECT id FROM transactions WHERE note='Кофе'`)
	if code, _ := a.post("/finance/categories/"+cafe+"/hide", nil); code != 200 {
		t.Fatal("скрыть категорию")
	}
	a.post("/finance/accounts/"+alif+"/hide", nil)
	if _, form := a.get("/finance/expenses/new"); strings.Contains(form, "Кафе и рестораны") || strings.Contains(form, "Карта Алиф") {
		t.Fatal("скрытые категория и счёт предлагаются в новой трате")
	}
	if _, form := a.get("/finance/tx/" + txID + "/edit"); !strings.Contains(form, "Кафе и рестораны") || !strings.Contains(form, "Карта Алиф") {
		t.Fatal("при правке старой траты скрытые категория и счёт должны остаться")
	}
	if _, body := a.get("/finance/expenses?month=2026-11&view=days"); !strings.Contains(body, "Кафе и рестораны") {
		t.Fatal("трата в скрытой категории пропала из матрицы")
	}
	a.post("/finance/categories/"+cafe+"/show", nil)
	if _, form := a.get("/finance/expenses/new"); !strings.Contains(form, "Кафе и рестораны") {
		t.Fatal("вернуть категорию")
	}
	// Нельзя скрыть последнюю категорию доходов и последний счёт.
	for _, n := range []string{"Подработка", "Подарок"} {
		a.post("/finance/categories/"+idOf(t, ta, `SELECT c.id FROM categories c JOIN users u ON u.id=c.user_id WHERE u.name='Аня' AND c.name=?`, n)+"/hide", nil)
	}
	salary := idOf(t, ta, `SELECT c.id FROM categories c JOIN users u ON u.id=c.user_id WHERE u.name='Аня' AND c.name='Зарплата'`)
	if code, body := a.post("/finance/categories/"+salary+"/hide", nil); code != 422 || !strings.Contains(body, "последнюю") {
		t.Fatalf("последняя категория доходов: %d %s", code, body)
	}
	for _, n := range []string{"Карта", "Наличные"} {
		a.post("/finance/accounts/"+idOf(t, ta, `SELECT a.id FROM accounts a JOIN users u ON u.id=a.user_id WHERE u.name='Аня' AND a.name=?`, n)+"/hide", nil)
	}
	usd := idOf(t, ta, `SELECT a.id FROM accounts a JOIN users u ON u.id=a.user_id WHERE u.name='Аня' AND a.name='Доллары'`)
	if code, body := a.post("/finance/accounts/"+usd+"/hide", nil); code != 422 || !strings.Contains(body, "последний") {
		t.Fatalf("последний счёт: %d %s", code, body)
	}
	// Б не трогает категории и счета А.
	for _, p := range []string{"/finance/categories/" + cafe + "/hide", "/finance/accounts/" + usd + "/show", "/finance/categories/" + cafe} {
		if code, _ := b.post(p, url.Values{"name": {"Взлом"}}); code != 404 {
			t.Fatalf("Б: %s → %d", p, code)
		}
	}
	if code, _ := b.get("/finance/categories/" + cafe + "/edit"); code != 404 {
		t.Fatal("Б открыл категорию А")
	}
	if _, body := b.get("/finance/settings"); strings.Contains(body, "Кафе") || strings.Contains(body, "Алиф") {
		t.Fatal("Б видит категории и счета А")
	}
}

func TestPasswordChangeAndLockout(t *testing.T) {
	ta := newTestApp(t)
	a, _ := ta.signup(t, "Аня")
	// Второй браузер того же пользователя.
	other := ta.newClient(t)
	other.get("/login")
	other.postForm("/login", url.Values{"name": {"Аня"}, "password": {"password123"}})
	if _, body := a.get("/account"); !strings.Contains(body, "ещё на 1") {
		t.Fatal("не видно другого устройства")
	}
	if code, body := a.post("/account/password", url.Values{"current": {"wrong-pass"}, "next": {"newpass456"}, "next2": {"newpass456"}}); code != 422 || !strings.Contains(body, "Текущий пароль") {
		t.Fatalf("неверный текущий: %d %s", code, body)
	}
	if code, body := a.post("/account/password", url.Values{"current": {"password123"}, "next": {"newpass456"}, "next2": {"other"}}); code != 422 || !strings.Contains(body, "не совпадают") {
		t.Fatalf("несовпадающие: %d %s", code, body)
	}
	if code, _ := a.post("/account/password", url.Values{"current": {"password123"}, "next": {"newpass456"}, "next2": {"newpass456"}}); code != 200 {
		t.Fatal("смена пароля")
	}
	if code, body := a.get("/today"); code != 200 || !strings.Contains(body, "Как самочувствие") {
		t.Fatal("текущий сеанс должен остаться")
	}
	if _, body := other.get("/today"); !strings.Contains(body, "Войдите, чтобы продолжить") {
		t.Fatal("другой сеанс должен выйти")
	}
	// Старый пароль больше не подходит, новый подходит.
	c := ta.newClient(t)
	if code, _ := c.postForm("/login", url.Values{"name": {"Аня"}, "password": {"password123"}}); code != 401 {
		t.Fatal("старый пароль подошёл")
	}
	// Ещё 4 ошибки — и даже верный пароль не пускает.
	for i := 0; i < 4; i++ {
		c.postForm("/login", url.Values{"name": {"Аня"}, "password": {"bad-pass"}})
	}
	code, body := c.postForm("/login", url.Values{"name": {"аня"}, "password": {"newpass456"}})
	if code != 429 || !strings.Contains(body, "Слишком много неудачных попыток") {
		t.Fatalf("блокировка после 5 ошибок: %d", code)
	}
	// Кнопка «Выйти на других устройствах».
	d := ta.newClient(t)
	ta.Auth.Limit.Success("Аня")
	d.postForm("/login", url.Values{"name": {"Аня"}, "password": {"newpass456"}})
	if code, body := a.post("/account/sessions/logout", nil); code != 200 || !strings.Contains(body, "Завершено сеансов: 1") {
		t.Fatalf("выйти на других: %s", body)
	}
	if _, body := d.get("/today"); !strings.Contains(body, "Войдите") {
		t.Fatal("сеанс не завершён")
	}
}

func TestSearchAndInlineCategory(t *testing.T) {
	ta := newTestApp(t)
	a, _ := ta.signup(t, "Аня")
	b, _ := ta.signup(t, "Боря")
	cat := func(user, name string) string {
		return idOf(t, ta, `SELECT c.id FROM categories c JOIN users u ON u.id=c.user_id WHERE u.name=? AND c.name=?`, user, name)
	}
	food, fun, salary := cat("Аня", "Еда"), cat("Аня", "Развлечения"), cat("Аня", "Зарплата")
	a.post("/finance/tx", url.Values{"kind": {"expense"}, "amount": {"55"}, "category": {food}, "date": {"2026-10-03"}, "note": {"Обед в столовой"}})
	a.post("/finance/tx", url.Values{"kind": {"expense"}, "amount": {"40"}, "category": {food}, "date": {"2026-11-24"}, "note": {"Ужин в СТОЛОВОЙ"}})
	a.post("/finance/tx", url.Values{"kind": {"expense"}, "amount": {"700"}, "category": {fun}, "date": {"2026-11-20"}, "note": {"Кино"}})
	b.post("/finance/tx", url.Values{"kind": {"expense"}, "amount": {"1"}, "category": {cat("Боря", "Еда")}, "note": {"Столовая Бори"}})

	_, body := a.get("/finance/expenses?month=2026-11&q=" + url.QueryEscape("столов"))
	if !strings.Contains(body, "Найдено 2 траты") || !strings.Contains(body, "Обед в столовой") || !strings.Contains(body, "Ужин в СТОЛОВОЙ") || strings.Contains(body, "Кино") {
		t.Fatal("поиск по всем месяцам без учёта регистра")
	}
	if strings.Contains(body, "Столовая Бори") {
		t.Fatal("поиск нашёл чужую трату")
	}
	if !strings.Contains(body, "95 сом.") {
		t.Fatal("итог найденного")
	}
	if _, body := a.get("/finance/expenses?q=" + url.QueryEscape("нет такого")); !strings.Contains(body, "ничего не нашлось") {
		t.Fatal("пустой поиск")
	}
	// Смена категории из таблицы и отмена.
	tx := idOf(t, ta, `SELECT id FROM transactions WHERE note='Кино'`)
	if _, body := a.get("/finance/expenses?month=2026-11"); !strings.Contains(body, `data-post-change="/finance/tx/`+tx+`/category/"`) {
		t.Fatal("нет выбора категории в таблице")
	}
	code, body := a.post("/finance/tx/"+tx+"/category/"+food, nil)
	if code != 200 || !strings.Contains(body, `"undo":"/finance/tx/`+tx+`/category/`+fun+`"`) {
		t.Fatalf("смена категории: %d %s", code, body)
	}
	if got := idOf(t, ta, `SELECT category_id FROM transactions WHERE id=?`, tx); got != food {
		t.Fatal("категория не изменилась")
	}
	a.post("/finance/tx/"+tx+"/category/"+fun, nil)
	if got := idOf(t, ta, `SELECT category_id FROM transactions WHERE id=?`, tx); got != fun {
		t.Fatal("отмена не вернула категорию")
	}
	// Нельзя перенести трату в категорию доходов или в чужую категорию; Б не трогает трату А.
	if code, _ := a.post("/finance/tx/"+tx+"/category/"+salary, nil); code != 404 {
		t.Fatal("трата перенесена в категорию доходов")
	}
	if code, _ := a.post("/finance/tx/"+tx+"/category/"+cat("Боря", "Еда"), nil); code != 404 {
		t.Fatal("трата перенесена в чужую категорию")
	}
	if code, _ := b.post("/finance/tx/"+tx+"/category/"+cat("Боря", "Еда"), nil); code != 404 {
		t.Fatal("Б поменял категорию траты А")
	}
}
