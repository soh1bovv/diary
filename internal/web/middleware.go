package web

import (
	"crypto/subtle"
	"log"
	"net/http"
	"runtime/debug"

	"diary/internal/auth"
)

const (
	csrfCookie     = "diary_csrf"
	sessionCookie_ = "diary_session"
)

func sessionCookie(r *http.Request) string {
	c, err := r.Cookie(sessionCookie_)
	if err != nil {
		return ""
	}
	return c.Value
}

// SetSession ставит cookie сессии.
func (c *Ctx) SetSession(tok string, maxAge int) {
	http.SetCookie(c.W, &http.Cookie{Name: sessionCookie_, Value: tok, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: c.R.TLS != nil, MaxAge: maxAge})
}

type csrfKey struct{}

// csrfToken берёт токен, положенный csrfMW в контекст.
func csrfToken(r *http.Request) string {
	if v, ok := r.Context().Value(csrfKey{}).(string); ok {
		return v
	}
	return ""
}

// csrfMW — защита от CSRF по схеме double submit: случайный токен в cookie (HttpOnly)
// и тот же токен в каждой форме (поле csrf) или в заголовке X-CSRF-Token у fetch.
func csrfMW(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tok := ""
		if c, err := r.Cookie(csrfCookie); err == nil && len(c.Value) == 64 {
			tok = c.Value
		}
		if tok == "" {
			tok = auth.RandomToken()
			http.SetCookie(w, &http.Cookie{Name: csrfCookie, Value: tok, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: r.TLS != nil})
		}
		if r.Method == http.MethodPost {
			sent := r.Header.Get("X-CSRF-Token")
			if sent == "" {
				sent = r.FormValue("csrf")
			}
			if subtle.ConstantTimeCompare([]byte(sent), []byte(tok)) != 1 {
				http.Error(w, "Форма устарела. Обновите страницу и попробуйте ещё раз.", http.StatusForbidden)
				return
			}
		}
		next.ServeHTTP(w, r.WithContext(contextWith(r, csrfKey{}, tok)))
	})
}

func (s *Server) limitBody(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		limit := int64(MaxBody)
		if l, ok := s.bigBody[r.URL.Path]; ok {
			limit = l
		}
		r.Body = http.MaxBytesReader(w, r.Body, limit)
		next.ServeHTTP(w, r)
	})
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; script-src 'self'; frame-ancestors 'none'; form-action 'self'")
		next.ServeHTTP(w, r)
	})
}

func recoverMW(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				log.Printf("panic %s %s: %v\n%s", r.Method, r.URL.Path, v, debug.Stack())
				http.Error(w, "Внутренняя ошибка", http.StatusInternalServerError)
			}
		}()
		next.ServeHTTP(w, r)
	})
}
