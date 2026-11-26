package app

import (
	"net/url"
	"strings"
	"testing"
)

func TestFirstRunSetupLoginLogout(t *testing.T) {
	ta := newTestApp(t)
	c := ta.newClient(t)

	// Первый запуск: любая страница ведёт на создание первого пользователя.
	code, body := c.get("/today")
	if code != 200 || !strings.Contains(body, "Создайте первого пользователя") {
		t.Fatalf("ожидалась страница первого пользователя, код %d", code)
	}
	// Без CSRF-токена POST отклоняется.
	res, err := c.hc.PostForm(c.base+"/setup", url.Values{"name": {"Аня"}, "password": {"password123"}, "password2": {"password123"}})
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 403 {
		t.Fatalf("POST без CSRF: код %d, ожидался 403", res.StatusCode)
	}
	// Несовпадающие пароли.
	if code, body := c.postForm("/setup", url.Values{"name": {"Аня"}, "password": {"password123"}, "password2": {"other"}}); code != 422 || !strings.Contains(body, "Пароли не совпадают") {
		t.Fatalf("несовпадающие пароли: код %d", code)
	}
	code, body = c.postForm("/setup", url.Values{"name": {"Аня"}, "password": {"password123"}, "password2": {"password123"}})
	if code != 200 || !strings.Contains(body, "Сегодня") {
		t.Fatalf("после создания ожидалась страница «Сегодня», код %d", code)
	}
	// Повторно создать «первого» нельзя.
	if code, body := c.get("/setup"); code != 200 || strings.Contains(body, "Создайте первого пользователя") {
		t.Fatal("/setup должен быть недоступен, когда пользователь уже есть")
	}
	// Выход.
	c.postForm("/logout", url.Values{})
	if _, body := c.get("/today"); !strings.Contains(body, "Войдите, чтобы продолжить") {
		t.Fatal("после выхода должна открываться страница входа")
	}
	// Неверный пароль.
	if code, body := c.postForm("/login", url.Values{"name": {"Аня"}, "password": {"wrongpass"}}); code != 401 || !strings.Contains(body, "Неверное имя или пароль") {
		t.Fatalf("неверный пароль: код %d", code)
	}
	if code, body := c.postForm("/login", url.Values{"name": {"аня"}, "password": {"password123"}}); code != 200 || !strings.Contains(body, "Сегодня") {
		t.Fatalf("вход без учёта регистра имени: код %d", code)
	}
}

func TestShellPagesRender(t *testing.T) {
	ta := newTestApp(t)
	c, _ := ta.signup(t, "Аня")
	for _, p := range []string{"/today", "/finance/expenses", "/finance/income", "/finance/subscriptions", "/finance/loans", "/finance/debts", "/health", "/contacts", "/month", "/data", "/users/new"} {
		code, body := c.get(p)
		if code != 200 {
			t.Errorf("%s: код %d", p, code)
		}
		if !strings.Contains(body, `class="bottombar"`) || !strings.Contains(body, `class="side"`) {
			t.Errorf("%s: нет бокового меню или нижней панели", p)
		}
	}
}
