// Package web — роутер, middleware, контекст обработчиков и шаблоны.
package web

import (
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"strings"
	"time"

	assets "diary/web"

	"diary/internal/auth"
	"diary/internal/prefs"
)

// Server собирает общие зависимости обработчиков всех модулей.
type Server struct {
	DB      *sql.DB
	Auth    *auth.Service
	Loc     *time.Location
	DataDir string
	// NowFunc можно подменить в тестах.
	NowFunc func() time.Time
	// Prefs — настройки пользователя (скрытые разделы).
	Prefs *prefs.Store

	mux   *http.ServeMux
	views *Renderer
	// bigBody — пути, которым разрешено большое тело запроса (загрузка резервной копии).
	bigBody map[string]int64
}

// HandlerFunc — обработчик с контекстом; ошибка превращается в ответ 500/404.
type HandlerFunc func(c *Ctx) error

// ErrNotFound — запись не найдена (или принадлежит другому пользователю).
var ErrNotFound = errors.New("не найдено")

// MaxBody — лимит тела обычного запроса.
const MaxBody = 1 << 20

// New создаёт сервер.
func New(d *sql.DB, a *auth.Service, loc *time.Location, dataDir string) (*Server, error) {
	r, err := NewRenderer()
	if err != nil {
		return nil, err
	}
	s := &Server{DB: d, Auth: a, Loc: loc, DataDir: dataDir, NowFunc: time.Now, mux: http.NewServeMux(), views: r, bigBody: map[string]int64{}, Prefs: &prefs.Store{DB: d}}
	static, _ := fs.Sub(assets.FS, "static")
	fileServer := http.FileServer(http.FS(static))
	s.mux.Handle("GET /static/", http.StripPrefix("/static/", cacheStatic(fileServer)))
	s.registerAuth()
	s.registerSettings()
	return s, nil
}

// Now — текущее время в часовом поясе приложения.
func (s *Server) Now() time.Time { return s.NowFunc().In(s.Loc) }

// Today — начало сегодняшних суток в часовом поясе приложения.
func (s *Server) Today() time.Time { return DayOf(s.Now()) }

// DayOf отбрасывает время суток.
func DayOf(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}

// Handle регистрирует обработчик, доступный только вошедшему пользователю.
func (s *Server) Handle(pattern string, h HandlerFunc) {
	s.mux.Handle(pattern, s.wrap(h, true))
}

// Public регистрирует обработчик без входа.
func (s *Server) Public(pattern string, h HandlerFunc) {
	s.mux.Handle(pattern, s.wrap(h, false))
}

// AllowBigBody разрешает пути большое тело запроса.
func (s *Server) AllowBigBody(path string, limit int64) { s.bigBody[path] = limit }

// Handler — корневой http.Handler со всеми middleware.
func (s *Server) Handler() http.Handler {
	return recoverMW(securityHeaders(s.limitBody(csrfMW(s.mux))))
}

func (s *Server) wrap(h HandlerFunc, needAuth bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c := &Ctx{W: w, R: r, S: s, csrf: csrfToken(r)}
		u, err := s.Auth.UserBySession(r.Context(), sessionCookie(r))
		if err != nil {
			s.fail(c, err)
			return
		}
		c.User = u
		if needAuth && u == nil {
			if c.WantsJSON() {
				c.W.Header().Set("Content-Type", "application/json; charset=utf-8")
				w.WriteHeader(http.StatusUnauthorized)
				w.Write([]byte(`{"ok":false,"error":"Сессия закончилась, войдите снова","redirect":"/login"}`))
				return
			}
			has, err := s.Auth.HasUsers(r.Context())
			if err != nil {
				s.fail(c, err)
				return
			}
			if !has {
				http.Redirect(w, r, "/setup", http.StatusSeeOther)
				return
			}
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		if err := h(c); err != nil {
			s.fail(c, err)
		}
	})
}

func (s *Server) fail(c *Ctx, err error) {
	if errors.Is(err, ErrNotFound) {
		if c.WantsJSON() {
			c.jsonStatus(http.StatusNotFound, Result{Error: "Запись не найдена"})
			return
		}
		c.W.WriteHeader(http.StatusNotFound)
		_ = c.S.views.Execute(c.W, "error", View{Title: "Не найдено", Data: "Такой страницы или записи нет.", User: c.User, CSRF: c.csrf})
		return
	}
	var mbe *http.MaxBytesError
	if errors.As(err, &mbe) {
		c.jsonStatus(http.StatusRequestEntityTooLarge, Result{Error: "Слишком большой запрос"})
		return
	}
	if errors.Is(err, context.Canceled) {
		return
	}
	// В лог попадают только метод, путь и текст ошибки — без тела запроса, паролей и сумм.
	log.Printf("ошибка %s %s: %v", c.R.Method, c.R.URL.Path, err)
	if c.WantsJSON() {
		c.jsonStatus(http.StatusInternalServerError, Result{Error: "Что-то пошло не так. Попробуйте ещё раз"})
		return
	}
	c.W.WriteHeader(http.StatusInternalServerError)
	_ = c.S.views.Execute(c.W, "error", View{Title: "Ошибка", Data: "Что-то пошло не так. Попробуйте обновить страницу.", User: c.User, CSRF: c.csrf})
}

func cacheStatic(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Ссылки в шаблонах содержат ?v=<хеш статики>: такие файлы не меняются, их можно хранить год.
		// Без версии (шрифты из CSS) — проверка по ETag, повторно файл не скачивается.
		etag := `"` + AssetVersion + `"`
		if r.URL.Query().Get("v") == AssetVersion || strings.HasPrefix(r.URL.Path, "fonts/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		w.Header().Set("ETag", etag)
		if r.Header.Get("If-None-Match") == etag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		h.ServeHTTP(w, r)
	})
}
