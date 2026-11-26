package web

import (
	"errors"
	"net/url"

	"diary/internal/auth"
)

type authForm struct {
	Name  string
	Error string
	First bool
	// Created — имя только что созданного пользователя.
	Created string
}

func (s *Server) registerAuth() {
	s.Public("GET /setup", func(c *Ctx) error {
		has, err := s.Auth.HasUsers(c.Context())
		if err != nil {
			return err
		}
		if has {
			return c.Redirect("/login")
		}
		return c.Page("auth/setup", View{Title: "Создайте первого пользователя", Bare: true, Data: authForm{First: true}})
	})
	s.Public("POST /setup", func(c *Ctx) error {
		has, err := s.Auth.HasUsers(c.Context())
		if err != nil {
			return err
		}
		if has {
			return c.Redirect("/login")
		}
		return s.createAndLogin(c, "auth/setup", true)
	})
	s.Public("GET /login", func(c *Ctx) error {
		has, err := s.Auth.HasUsers(c.Context())
		if err != nil {
			return err
		}
		if !has {
			return c.Redirect("/setup")
		}
		if c.User != nil {
			return c.Redirect("/today")
		}
		return c.Page("auth/login", View{Title: "Вход", Bare: true, Data: authForm{}})
	})
	s.Public("POST /login", func(c *Ctx) error {
		name := c.Form("name")
		u, err := s.Auth.Authenticate(c.Context(), name, c.R.FormValue("password"))
		if errors.Is(err, auth.ErrBadLogin) {
			c.W.WriteHeader(401)
			return c.Page("auth/login", View{Title: "Вход", Bare: true, Data: authForm{Name: name, Error: err.Error()}})
		}
		if err != nil {
			return err
		}
		return s.startSession(c, u)
	})
	s.Public("POST /logout", func(c *Ctx) error {
		if tok := sessionCookie(c.R); tok != "" {
			if err := s.Auth.DeleteSession(c.Context(), tok); err != nil {
				return err
			}
		}
		c.SetSession("", -1)
		return c.Redirect("/login")
	})
	s.Handle("GET /users/new", func(c *Ctx) error {
		return c.Page("auth/newuser", View{Title: "Новый пользователь", Subtitle: "Отдельный вход со своими данными", Data: authForm{Created: c.R.URL.Query().Get("created")}})
	})
	s.Handle("POST /users/new", func(c *Ctx) error {
		return s.createAndLogin(c, "auth/newuser", false)
	})
	s.Handle("GET /{$}", func(c *Ctx) error { return c.Redirect("/today") })
}

func (s *Server) createAndLogin(c *Ctx, page string, first bool) error {
	name := c.Form("name")
	pass := c.R.FormValue("password")
	fail := func(msg string) error {
		c.W.WriteHeader(422)
		v := View{Title: "Создайте первого пользователя", Bare: first, Data: authForm{Name: name, Error: msg, First: first}}
		if !first {
			v.Title = "Новый пользователь"
		}
		return c.Page(page, v)
	}
	if pass != c.R.FormValue("password2") {
		return fail("Пароли не совпадают")
	}
	u, err := s.Auth.CreateUser(c.Context(), name, pass)
	switch {
	case errors.Is(err, auth.ErrNameEmpty), errors.Is(err, auth.ErrNameTaken), errors.Is(err, auth.ErrPassShort), errors.Is(err, auth.ErrPassTooLong):
		return fail(err.Error())
	case err != nil:
		return err
	}
	if !first {
		// Новый пользователь создан из-под текущего: текущая сессия остаётся, вход нового — отдельно.
		return c.Redirect("/users/new?created=" + url.QueryEscape(u.Name))
	}
	return s.startSession(c, u)
}

func (s *Server) startSession(c *Ctx, u *auth.User) error {
	tok, _, err := s.Auth.NewSession(c.Context(), u.ID)
	if err != nil {
		return err
	}
	c.SetSession(tok, int(auth.SessionTTL.Seconds()))
	return c.Redirect("/today")
}
