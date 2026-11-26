package app

import (
	"net/url"
	"strings"
	"testing"
)

func TestContactsHTTP(t *testing.T) {
	ta := newTestApp(t)
	a, _ := ta.signup(t, "Аня")
	b, _ := ta.signup(t, "Боря")

	if _, body := a.get("/contacts"); !strings.Contains(body, "Здесь будут люди") {
		t.Fatal("нет пустого состояния")
	}
	// Без имени не сохраняется.
	if code, body := a.post("/contacts", url.Values{"phone": {"+992"}}); code != 422 || !strings.Contains(body, "Введите имя") {
		t.Fatalf("без имени: %d %s", code, body)
	}
	if code, body := a.post("/contacts", url.Values{"name": {"Миша"}, "description": {"Одноклассник"}, "phone": {"+992 92 333 44 55"}, "bday_day": {"14"}, "bday_month": {"3"}}); code != 200 || !strings.Contains(body, `"toast":"Сохранено"`) {
		t.Fatalf("создание: %d %s", code, body)
	}
	// Форма из JS может прийти и как multipart.
	if code, body := a.postMultipart("/contacts", map[string][]string{"name": {"Матвей"}, "tag": {"1", "2"}}); code != 200 {
		t.Fatalf("multipart: %d %s", code, body)
	}
	_, body := a.get("/contacts")
	if !strings.Contains(body, "Матвей") {
		t.Fatal("контакт из multipart-формы не сохранился")
	}
	if !strings.Contains(body, "Миша") || !strings.Contains(body, "2 контакта") {
		t.Fatal("контакт не появился в списке")
	}
	id := ta.firstContactID(t)
	_, card := a.get("/contacts/" + id)
	if !strings.Contains(card, "14 марта") || !strings.Contains(card, "Одноклассник") {
		t.Fatal("карточка не показывает данные")
	}
	// Другой пользователь не видит ни список, ни карточку, ни форму правки.
	if _, body := b.get("/contacts"); strings.Contains(body, "Миша") {
		t.Fatal("Б видит контакт А в списке")
	}
	for _, p := range []string{"/contacts/" + id, "/contacts/" + id + "/edit"} {
		if code, _ := b.get(p); code != 404 {
			t.Fatalf("Б открыл %s: код %d", p, code)
		}
	}
	if code, _ := b.post("/contacts/"+id+"/delete", nil); code != 404 {
		t.Fatalf("Б удалил контакт А: %d", code)
	}
	// Удаление и отмена.
	code, body := a.post("/contacts/"+id+"/delete", nil)
	if code != 200 || !strings.Contains(body, `"undo":"/contacts/`+id+`/restore"`) {
		t.Fatalf("удаление: %d %s", code, body)
	}
	if code, _ := a.get("/contacts/" + id); code != 404 {
		t.Fatal("удалённый контакт открывается")
	}
	if code, _ := a.post("/contacts/"+id+"/restore", nil); code != 200 {
		t.Fatal("отмена удаления")
	}
	if code, _ := a.get("/contacts/" + id); code != 200 {
		t.Fatal("контакт не вернулся")
	}
	// «Вспомнить людей».
	if _, body := a.get("/contacts/memory?mode=quiz"); !strings.Contains(body, "Миша") {
		t.Fatal("викторина не показывает контакт с описанием")
	}
}

func (ta *testApp) firstContactID(t *testing.T) string {
	var id string
	if err := ta.DB.QueryRow(`SELECT id FROM contacts ORDER BY id LIMIT 1`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}
