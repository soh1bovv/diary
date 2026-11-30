package web

import "diary/internal/prefs"

// SectionRow — строка раздела на экране «Настройки».
type SectionRow struct {
	prefs.Section
	Hidden bool
}

func (s *Server) registerSettings() {
	s.Handle("GET /settings", func(c *Ctx) error {
		hidden := c.HiddenSet()
		rows := make([]SectionRow, len(prefs.Sections))
		for i, sec := range prefs.Sections {
			rows[i] = SectionRow{Section: sec, Hidden: hidden[sec.Key]}
		}
		return c.Page("settings/page", View{Title: "Настройки", Subtitle: "Разделы, категории и счета, пароль", Data: rows})
	})
	s.Handle("POST /settings/sections/{key}", func(c *Ctx) error {
		key := c.R.PathValue("key")
		if !prefs.Valid(key) {
			return ErrNotFound
		}
		hide := c.Form("hidden") == "1"
		if err := s.Prefs.SetHidden(c.Context(), c.UID(), key, hide); err != nil {
			return err
		}
		if hide {
			return c.Reply(Result{Toast: "Раздел убран", Undo: "/settings/sections/" + key + "/show"})
		}
		return c.Reply(Result{Toast: "Раздел возвращён"})
	})
	// Отмена из тоста: «Отменить» отправляет POST без полей.
	s.Handle("POST /settings/sections/{key}/show", func(c *Ctx) error {
		key := c.R.PathValue("key")
		if !prefs.Valid(key) {
			return ErrNotFound
		}
		if err := s.Prefs.SetHidden(c.Context(), c.UID(), key, false); err != nil {
			return err
		}
		return c.Reply(Result{Toast: "Раздел возвращён"})
	})
}
