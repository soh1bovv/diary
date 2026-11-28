package app

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

// Заметка контакта показывается в списке, если «Кто это» пусто, и находится поиском.
func TestContactNoteInList(t *testing.T) {
	ta := newTestApp(t)
	a, _ := ta.signup(t, "Аня")
	a.post("/contacts", url.Values{"name": {"Дилшод"}, "note": {"Сосед по даче\nвторая строка"}})
	a.post("/contacts", url.Values{"name": {"Рустам"}})
	_, body := a.get("/contacts")
	if !strings.Contains(body, "Сосед по даче") || strings.Contains(body, "вторая строка") {
		t.Fatal("в списке нет первой строки заметки")
	}
	if !strings.Contains(body, "без заметки: 1") {
		t.Fatal("контакт с заметкой считается «без заметки»")
	}
	if _, body := a.get("/contacts?q=" + url.QueryEscape("дач")); !strings.Contains(body, "Дилшод") || strings.Contains(body, "Рустам") {
		t.Fatal("поиск по заметке")
	}
}

// Статика: ссылки с версией, долгий кеш, повторный запрос — 304.
func TestStaticCaching(t *testing.T) {
	ta := newTestApp(t)
	a, _ := ta.signup(t, "Аня")
	_, body := a.get("/today")
	m := regexp.MustCompile(`href="(/static/vendor/bootstrap\.min\.css\?v=[0-9a-f]{12})"`).FindStringSubmatch(body)
	if m == nil {
		t.Fatal("ссылка на Bootstrap без версии")
	}
	if !strings.Contains(body, `data-fin-toggle`) || !strings.Contains(body, `id="fin-sub" hidden`) {
		t.Fatal("«Финансы» должны раскрываться кнопкой, подменю свёрнуто вне финансов")
	}
	res, err := http.Get(ta.srv.URL + m[1])
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if !strings.Contains(res.Header.Get("Cache-Control"), "immutable") {
		t.Fatalf("Cache-Control: %q", res.Header.Get("Cache-Control"))
	}
	req, _ := http.NewRequest("GET", ta.srv.URL+"/static/app.css", nil)
	req.Header.Set("If-None-Match", res.Header.Get("ETag"))
	res2, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res2.Body.Close()
	if res2.StatusCode != http.StatusNotModified {
		t.Fatalf("повторный запрос: %d", res2.StatusCode)
	}
}
