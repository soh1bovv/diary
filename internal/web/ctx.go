package web

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"diary/internal/auth"
	"diary/internal/money"
)

// Ctx — контекст одного запроса.
type Ctx struct {
	W    http.ResponseWriter
	R    *http.Request
	S    *Server
	User *auth.User
	csrf string
	// hidden — скрытые разделы пользователя (загружаются один раз за запрос).
	hidden map[string]bool
}

// Hidden — скрыт ли раздел (deposits, loans, debts, workouts) у текущего пользователя.
func (c *Ctx) Hidden(key string) bool { return c.HiddenSet()[key] }

// HiddenSet — все скрытые разделы текущего пользователя.
func (c *Ctx) HiddenSet() map[string]bool {
	if c.hidden == nil {
		c.hidden = map[string]bool{}
		if c.User != nil {
			if m, err := c.S.Prefs.Hidden(c.Context(), c.User.ID); err == nil {
				c.hidden = m
			}
		}
	}
	return c.hidden
}

// Link — ссылка для «Назад» и хлебных крошек.
type Link struct {
	Title string
	URL   string
}

// View — данные страницы для общего макета.
type View struct {
	Title    string
	Subtitle string
	// Active — пункт меню: today, finance, health, contacts, month.
	Active string
	// Sub — подпункт «Финансов»: expenses, income, subscriptions, loans, debts.
	Sub      string
	QuickAdd bool
	Back     *Link
	Crumbs   []Link
	// HeadRight — дополнительный текст справа от заголовка (не используется большинством страниц).
	Data any

	Page    string
	CSRF    string
	User    *auth.User
	Now     time.Time
	Partial bool
	Bare    bool
	// Hidden — скрытые пользователем разделы (меню и «Быстро добавить» их не показывают).
	Hidden map[string]bool
}

// Result — JSON-ответ на POST из форм и кнопок.
type Result struct {
	OK       bool   `json:"ok"`
	Toast    string `json:"toast,omitempty"`
	Undo     string `json:"undo,omitempty"`
	Redirect string `json:"redirect,omitempty"`
	Error    string `json:"error,omitempty"`
	// Dialog — URL фрагмента, который нужно открыть следующим (цепочки «выбрать → форма»).
	Dialog string `json:"dialog,omitempty"`
}

// Context — контекст запроса.
func (c *Ctx) Context() context.Context { return c.R.Context() }

// UID — id текущего пользователя.
func (c *Ctx) UID() int64 { return c.User.ID }

// WantsJSON — запрос из JS (fetch) ждёт JSON.
func (c *Ctx) WantsJSON() bool {
	return c.R.Header.Get("X-Requested-With") == "fetch"
}

// Partial — нужен только фрагмент (основная часть страницы или диалог).
func (c *Ctx) Partial() bool { return c.R.Header.Get("X-Partial") != "" }

// Page рисует страницу с общим макетом (или только основную часть при обновлении без перезагрузки).
func (c *Ctx) Page(name string, v View) error {
	v.Page = name
	v.CSRF = c.csrf
	v.User = c.User
	v.Now = c.S.Now()
	v.Partial = c.Partial()
	v.Hidden = c.HiddenSet()
	c.W.Header().Set("Content-Type", "text/html; charset=utf-8")
	c.W.Header().Set("Cache-Control", "no-store")
	if v.Partial {
		return c.S.views.Execute(c.W, "main", v)
	}
	return c.S.views.Execute(c.W, "layout", v)
}

// Fragment рисует отдельный шаблон (содержимое диалога).
func (c *Ctx) Fragment(name string, data any) error {
	c.W.Header().Set("Content-Type", "text/html; charset=utf-8")
	c.W.Header().Set("Cache-Control", "no-store")
	return c.S.views.Execute(c.W, name, Frag{CSRF: c.csrf, Data: data, Now: c.S.Now()})
}

// Frag — данные фрагмента.
type Frag struct {
	CSRF string
	Data any
	Now  time.Time
}

func (c *Ctx) jsonStatus(status int, r Result) {
	c.W.Header().Set("Content-Type", "application/json; charset=utf-8")
	c.W.Header().Set("Cache-Control", "no-store")
	c.W.WriteHeader(status)
	_ = json.NewEncoder(c.W).Encode(r)
}

// Reply отвечает на POST: JSON для fetch, иначе редирект назад.
func (c *Ctx) Reply(r Result) error {
	r.OK = r.Error == ""
	if c.WantsJSON() {
		status := http.StatusOK
		if !r.OK {
			status = http.StatusUnprocessableEntity
		}
		c.jsonStatus(status, r)
		return nil
	}
	to := r.Redirect
	if to == "" {
		to = c.backURL()
	}
	http.Redirect(c.W, c.R, to, http.StatusSeeOther)
	return nil
}

// Saved — стандартный ответ «Сохранено».
func (c *Ctx) Saved() error { return c.Reply(Result{Toast: "Сохранено"}) }

// Deleted — «Запись удалена. Отменить».
func (c *Ctx) Deleted(undoURL string) error {
	return c.Reply(Result{Toast: "Запись удалена", Undo: undoURL})
}

// Invalid — ошибка ввода, показывается в форме.
func (c *Ctx) Invalid(msg string) error { return c.Reply(Result{Error: msg}) }

func (c *Ctx) backURL() string {
	ref := c.R.Referer()
	if u, err := url.Parse(ref); err == nil && ref != "" && (u.Host == "" || u.Host == c.R.Host) {
		return u.RequestURI()
	}
	return "/"
}

// ParseForm разбирает тело формы в любом формате (urlencoded или multipart).
func (c *Ctx) ParseForm() error {
	err := c.R.ParseMultipartForm(MaxBody)
	if err != nil && !errors.Is(err, http.ErrNotMultipart) {
		return err
	}
	return nil
}

// FormList — все значения поля (чекбоксы).
func (c *Ctx) FormList(key string) []string {
	_ = c.ParseForm()
	return c.R.Form[key]
}

// Form возвращает обрезанное значение поля формы.
func (c *Ctx) Form(key string) string { return strings.TrimSpace(c.R.FormValue(key)) }

// FormInt — целое из формы (0, если пусто или неверно).
func (c *Ctx) FormInt(key string) int64 {
	n, _ := strconv.ParseInt(c.Form(key), 10, 64)
	return n
}

// FormMoney — сумма из формы; ok=false, если пусто или неверно.
func (c *Ctx) FormMoney(key string) (int64, bool) {
	v, err := money.Parse(c.Form(key))
	return v, err == nil && v > 0
}

// FormDate — дата из формы (YYYY-MM-DD); пустое значение даёт def.
func (c *Ctx) FormDate(key string, def time.Time) (time.Time, bool) {
	v := c.Form(key)
	if v == "" {
		return def, true
	}
	t, err := time.ParseInLocation("2006-01-02", v, c.S.Loc)
	return t, err == nil
}

// ID — числовой параметр пути {id}.
func (c *Ctx) ID() (int64, error) { return c.PathInt("id") }

// PathInt — числовой параметр пути.
func (c *Ctx) PathInt(name string) (int64, error) {
	n, err := strconv.ParseInt(c.R.PathValue(name), 10, 64)
	if err != nil || n <= 0 {
		return 0, ErrNotFound
	}
	return n, nil
}

// QueryInt — числовой параметр запроса.
func (c *Ctx) QueryInt(name string) int64 {
	n, _ := strconv.ParseInt(c.R.URL.Query().Get(name), 10, 64)
	return n
}

// Month — месяц из ?month=2026-11 (первое число), по умолчанию текущий.
func (c *Ctx) Month() time.Time {
	return ParseMonth(c.R.URL.Query().Get("month"), c.S.Now())
}

// ParseMonth разбирает «2026-11»; при ошибке — месяц now.
func ParseMonth(s string, now time.Time) time.Time {
	if t, err := time.ParseInLocation("2006-01", s, now.Location()); err == nil && t.Year() >= 1900 && t.Year() <= 9999 {
		return t
	}
	return time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
}

// Redirect — обычный редирект.
func (c *Ctx) Redirect(to string) error {
	http.Redirect(c.W, c.R, to, http.StatusSeeOther)
	return nil
}
