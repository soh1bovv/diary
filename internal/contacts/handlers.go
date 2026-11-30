package contacts

import (
	"math/rand/v2"
	"strconv"
	"strings"
	"time"

	"diary/internal/web"
)

// Handlers — HTTP-обработчики контактов.
type Handlers struct {
	Store *Store
	// DebtsCard рисует карточку долгов на странице контакта (добавляется модулем финансов).
	DebtsCard func(c *web.Ctx, contactID int64) (any, error)
}

// Register подключает маршруты контактов.
func Register(s *web.Server, st *Store) *Handlers {
	h := &Handlers{Store: st}
	s.Handle("GET /contacts", h.list)
	s.Handle("GET /contacts/memory", h.memory)
	s.Handle("GET /contacts/new", h.form)
	s.Handle("POST /contacts", h.save)
	s.Handle("GET /contacts/{id}", h.card)
	s.Handle("GET /contacts/{id}/edit", h.form)
	s.Handle("POST /contacts/{id}", h.save)
	s.Handle("POST /contacts/{id}/delete", h.delete)
	s.Handle("POST /contacts/{id}/restore", h.restore)
	s.Handle("GET /contacts/{id}/describe", h.describeForm)
	s.Handle("POST /contacts/{id}/describe", h.describe)
	s.Handle("POST /contacts/{id}/memory-skip", h.memorySkip)
	s.Handle("POST /contacts/{id}/memory-return", h.memoryReturn)
	return h
}

func rnd() *rand.Rand {
	return rand.New(rand.NewPCG(uint64(time.Now().UnixNano()), 7))
}

func (h *Handlers) list(c *web.Ctx) error {
	all, err := h.Store.List(c.Context(), c.UID())
	if err != nil {
		return err
	}
	tags, err := h.Store.Tags(c.Context(), c.UID())
	if err != nil {
		return err
	}
	tagID := c.QueryInt("tag")
	q := strings.TrimSpace(c.R.URL.Query().Get("q"))
	v := ListView{Contacts: Filter(all, tagID, q), Total: len(all), NoNote: CountNoNote(all), Tags: tags, TagID: tagID, Query: q, Filtered: tagID != 0 || q != ""}
	return c.Page("contacts/list", web.View{Title: "Контакты", Subtitle: "Люди, которых вы знаете, и что о них известно", Active: "contacts", Data: v})
}

// CardView — данные карточки контакта.
type CardView struct {
	C     *Contact
	Debts any
}

func (h *Handlers) card(c *web.Ctx) error {
	id, err := c.ID()
	if err != nil {
		return err
	}
	ct, err := h.Store.Get(c.Context(), c.UID(), id)
	if err != nil {
		return err
	}
	if ct == nil {
		return web.ErrNotFound
	}
	v := CardView{C: ct}
	if h.DebtsCard != nil && !c.Hidden("debts") {
		if v.Debts, err = h.DebtsCard(c, id); err != nil {
			return err
		}
	}
	return c.Page("contacts/card", web.View{Title: ct.Name, Active: "contacts",
		Back:   &web.Link{Title: "Назад к контактам", URL: "/contacts"},
		Crumbs: []web.Link{{Title: "Контакты", URL: "/contacts"}, {Title: ct.Name}}, Data: v})
}

// FormView — данные формы контакта.
type FormView struct {
	C      *Contact
	Tags   []Tag
	Others []Contact
	Months []string
}

func (h *Handlers) form(c *web.Ctx) error {
	ct := &Contact{}
	if c.R.PathValue("id") != "" {
		id, err := c.ID()
		if err != nil {
			return err
		}
		if ct, err = h.Store.Get(c.Context(), c.UID(), id); err != nil {
			return err
		}
		if ct == nil {
			return web.ErrNotFound
		}
	}
	tags, err := h.Store.Tags(c.Context(), c.UID())
	if err != nil {
		return err
	}
	names, err := h.Store.Names(c.Context(), c.UID())
	if err != nil {
		return err
	}
	var others []Contact
	for _, n := range names {
		if n.ID != ct.ID {
			others = append(others, n)
		}
	}
	months := make([]string, 12)
	for i := range months {
		months[i] = monthName(i + 1)
	}
	return c.Fragment("contacts/form", FormView{C: ct, Tags: tags, Others: others, Months: months})
}

func monthName(m int) string {
	return []string{"января", "февраля", "марта", "апреля", "мая", "июня", "июля", "августа", "сентября", "октября", "ноября", "декабря"}[m-1]
}

func (h *Handlers) save(c *web.Ctx) error {
	var id int64
	if c.R.PathValue("id") != "" {
		var err error
		if id, err = c.ID(); err != nil {
			return err
		}
	}
	if err := c.ParseForm(); err != nil {
		return err
	}
	in := Input{Name: c.Form("name"), Phone: c.Form("phone"), Description: c.Form("description"), Occupation: c.Form("occupation"),
		HowMet: c.Form("how_met"), Note: c.Form("note"), NewTag: c.Form("new_tag"), NewLinkTo: c.FormInt("link_to"), NewLinkLabel: c.Form("link_label")}
	for _, v := range c.R.Form["tag"] {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil {
			in.TagIDs = append(in.TagIDs, n)
		}
	}
	for _, v := range c.R.Form["remove_link"] {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil {
			in.RemoveLinks = append(in.RemoveLinks, n)
		}
	}
	bd, err := ParseBirthday(c.Form("bday_day"), c.Form("bday_month"))
	if err != nil {
		return c.Invalid(err.Error())
	}
	in.Birthday = bd
	if msg := in.Validate(); msg != "" {
		return c.Invalid(msg)
	}
	if _, err := h.Store.Save(c.Context(), c.UID(), id, in); err != nil {
		return err
	}
	return c.Saved()
}

func (h *Handlers) delete(c *web.Ctx) error {
	id, err := c.ID()
	if err != nil {
		return err
	}
	ok, err := h.Store.Delete(c.Context(), c.UID(), id)
	if err != nil {
		return err
	}
	if !ok {
		return web.ErrNotFound
	}
	return c.Reply(web.Result{Toast: "Запись удалена", Undo: "/contacts/" + strconv.FormatInt(id, 10) + "/restore", Redirect: "/contacts"})
}

func (h *Handlers) restore(c *web.Ctx) error {
	id, err := c.ID()
	if err != nil {
		return err
	}
	ok, err := h.Store.Restore(c.Context(), c.UID(), id)
	if err != nil {
		return err
	}
	if !ok {
		return web.ErrNotFound
	}
	return c.Reply(web.Result{Toast: "Запись восстановлена"})
}

// MemoryView — данные «Вспомнить людей».
type MemoryView struct {
	Mode    string
	Card    *Contact
	Quiz    *Quiz
	Total   int
	Skipped []*Contact
}

func (h *Handlers) memory(c *web.Ctx) error {
	all, err := h.Store.List(c.Context(), c.UID())
	if err != nil {
		return err
	}
	v := MemoryView{Mode: c.R.URL.Query().Get("mode"), Total: len(all)}
	skip := c.QueryInt("skip")
	if v.Mode == "quiz" {
		v.Quiz = PickQuiz(all, skip, rnd())
	} else {
		v.Mode = "card"
		v.Card = PickForMemory(all, skip, rnd())
	}
	for _, ct := range all {
		if ct.MemorySkip {
			v.Skipped = append(v.Skipped, ct)
		}
	}
	return c.Page("contacts/memory", web.View{Title: "Контакты", Subtitle: "Освежите память о людях из вашей книги", Active: "contacts", Data: v})
}

func (h *Handlers) describeForm(c *web.Ctx) error {
	id, err := c.ID()
	if err != nil {
		return err
	}
	ct, err := h.Store.Get(c.Context(), c.UID(), id)
	if err != nil {
		return err
	}
	if ct == nil {
		return web.ErrNotFound
	}
	return c.Fragment("contacts/describe", ct)
}

func (h *Handlers) describe(c *web.Ctx) error {
	id, err := c.ID()
	if err != nil {
		return err
	}
	text := c.Form("description")
	if text == "" {
		return c.Invalid("Напишите, кто это")
	}
	ok, err := h.Store.SetDescription(c.Context(), c.UID(), id, text)
	if err != nil {
		return err
	}
	if !ok {
		return web.ErrNotFound
	}
	return c.Reply(web.Result{Toast: "Сохранено", Redirect: c.Form("next")})
}

func (h *Handlers) memorySkip(c *web.Ctx) error {
	id, err := c.ID()
	if err != nil {
		return err
	}
	ok, err := h.Store.SetMemorySkip(c.Context(), c.UID(), id, true)
	if err != nil {
		return err
	}
	if !ok {
		return web.ErrNotFound
	}
	return c.Reply(web.Result{Toast: "Больше не будем спрашивать", Undo: "/contacts/" + strconv.FormatInt(id, 10) + "/memory-return"})
}

func (h *Handlers) memoryReturn(c *web.Ctx) error {
	id, err := c.ID()
	if err != nil {
		return err
	}
	if _, err := h.Store.SetMemorySkip(c.Context(), c.UID(), id, false); err != nil {
		return err
	}
	return c.Reply(web.Result{Toast: "Вернули в «Вспомнить людей»"})
}
