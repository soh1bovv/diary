package finance

import (
	"strconv"
	"unicode/utf8"

	"diary/internal/money"
	"diary/internal/web"
)

// RegisterSettings подключает экран «Категории и счета».
func (h *Handlers) RegisterSettings(s *web.Server) {
	s.Handle("GET /finance/settings", h.settings)
	s.Handle("GET /finance/categories/new", h.categoryForm)
	s.Handle("GET /finance/categories/{id}/edit", h.categoryForm)
	s.Handle("POST /finance/categories", h.categorySave)
	s.Handle("POST /finance/categories/{id}", h.categorySave)
	s.Handle("GET /finance/accounts/new", h.accountForm)
	s.Handle("POST /finance/accounts", h.accountSave)
	for _, x := range []struct{ path, table string }{{"categories", "categories"}, {"accounts", "accounts"}} {
		x := x
		s.Handle("POST /finance/"+x.path+"/{id}/hide", h.archive(x.table, true))
		s.Handle("POST /finance/"+x.path+"/{id}/show", h.archive(x.table, false))
	}
}

// SettingsView — экран «Категории и счета».
type SettingsView struct {
	Expense, Income []Category
	Accounts        []AccountBalance
}

func (h *Handlers) settings(c *web.Ctx) error {
	ctx, uid := c.Context(), c.UID()
	var v SettingsView
	var err error
	if v.Expense, err = h.Svc.Store.AllCategories(ctx, uid, Expense); err != nil {
		return err
	}
	if v.Income, err = h.Svc.Store.AllCategories(ctx, uid, Income); err != nil {
		return err
	}
	accs, err := h.Svc.Store.AllAccounts(ctx, uid)
	if err != nil {
		return err
	}
	flows, err := h.Svc.Store.Flows(ctx, uid)
	if err != nil {
		return err
	}
	for _, a := range accs {
		v.Accounts = append(v.Accounts, AccountBalance{Account: a, Balance: a.OpeningBalance + flows[a.ID]})
	}
	return c.Page("finance/settings", web.View{Title: "Категории и счета", Active: "finance", Sub: "expenses",
		Back:   &web.Link{Title: "Назад", URL: "/finance/expenses"},
		Crumbs: []web.Link{{Title: "Финансы", URL: "/finance/expenses"}, {Title: "Категории и счета"}}, Data: v})
}

// CategoryFormView — форма категории.
type CategoryFormView struct {
	C    *Category
	Kind string
}

func (h *Handlers) categoryForm(c *web.Ctx) error {
	v := CategoryFormView{Kind: c.R.URL.Query().Get("kind")}
	if c.R.PathValue("id") != "" {
		id, err := c.ID()
		if err != nil {
			return err
		}
		if v.C, err = h.Svc.Store.Category(c.Context(), c.UID(), id); err != nil {
			return err
		}
		if v.C == nil {
			return web.ErrNotFound
		}
		v.Kind = v.C.Kind
	}
	if v.Kind != Income {
		v.Kind = Expense
	}
	return c.Fragment("finance/categoryform", v)
}

func validName(name string) string {
	switch {
	case name == "":
		return "Введите название"
	case utf8.RuneCountInString(name) > 60:
		return "Слишком длинное название"
	}
	return ""
}

func (h *Handlers) categorySave(c *web.Ctx) error {
	ctx, uid := c.Context(), c.UID()
	id, err := optionalID(c)
	if err != nil {
		return err
	}
	kind := c.Form("kind")
	if id != 0 {
		old, err := h.Svc.Store.Category(ctx, uid, id)
		if err != nil {
			return err
		}
		if old == nil {
			return web.ErrNotFound
		}
		kind = old.Kind
	}
	if kind != Expense && kind != Income {
		return c.Invalid("Неизвестный вид категории")
	}
	name := c.Form("name")
	if msg := validName(name); msg != "" {
		return c.Invalid(msg)
	}
	if taken, err := h.Svc.Store.NameTaken(ctx, uid, "categories", kind, name, id); err != nil {
		return err
	} else if taken {
		return c.Invalid("Такая категория уже есть")
	}
	var budget *int64
	if kind == Expense && c.Form("budget") != "" {
		b, ok := c.FormMoney("budget")
		if !ok {
			return c.Invalid("Введите бюджет больше нуля или оставьте поле пустым")
		}
		budget = &b
	}
	if _, ok, err := h.Svc.Store.SaveCategory(ctx, uid, id, kind, name, budget); err != nil {
		return err
	} else if !ok {
		return web.ErrNotFound
	}
	return c.Saved()
}

// AccountFormView — форма счёта.
type AccountFormView struct {
	A *Account
}

func (h *Handlers) accountForm(c *web.Ctx) error {
	var v AccountFormView
	if c.R.PathValue("id") != "" {
		id, err := c.ID()
		if err != nil {
			return err
		}
		if v.A, err = h.Svc.Store.Account(c.Context(), c.UID(), id); err != nil {
			return err
		}
		if v.A == nil {
			return web.ErrNotFound
		}
	}
	return c.Fragment("finance/accountform", v)
}

func (h *Handlers) accountSave(c *web.Ctx) error {
	ctx, uid := c.Context(), c.UID()
	id, err := optionalID(c)
	if err != nil {
		return err
	}
	currency := c.Form("currency")
	if id != 0 {
		old, err := h.Svc.Store.Account(ctx, uid, id)
		if err != nil {
			return err
		}
		if old == nil {
			return web.ErrNotFound
		}
		currency = old.Currency
	}
	if !money.ValidCurrency(currency) {
		return c.Invalid("Выберите валюту")
	}
	name := c.Form("name")
	if msg := validName(name); msg != "" {
		return c.Invalid(msg)
	}
	if taken, err := h.Svc.Store.NameTaken(ctx, uid, "accounts", "", name, id); err != nil {
		return err
	} else if taken {
		return c.Invalid("Такой счёт уже есть")
	}
	var opening int64
	if raw := c.Form("opening"); raw != "" {
		neg := false
		if t := trimMinus(raw); t != raw {
			neg, raw = true, t
		}
		v, err := money.Parse(raw)
		if err != nil {
			return c.Invalid("Введите остаток числом, например 4 870")
		}
		if neg {
			v = -v
		}
		opening = v
	}
	if _, ok, err := h.Svc.Store.SaveAccount(ctx, uid, id, name, currency, opening); err != nil {
		return err
	} else if !ok {
		return web.ErrNotFound
	}
	return c.Saved()
}

// archive скрывает или возвращает категорию либо счёт. Последний активный счёт и последнюю
// категорию вида скрыть нельзя — формам нужно хотя бы по одному.
func (h *Handlers) archive(table string, hide bool) web.HandlerFunc {
	return func(c *web.Ctx) error {
		ctx, uid := c.Context(), c.UID()
		id, err := c.ID()
		if err != nil {
			return err
		}
		if hide {
			switch table {
			case "categories":
				cat, err := h.Svc.Store.Category(ctx, uid, id)
				if err != nil {
					return err
				}
				if cat == nil {
					return web.ErrNotFound
				}
				active, err := h.Svc.Store.Categories(ctx, uid, cat.Kind)
				if err != nil {
					return err
				}
				if len(active) <= 1 && !cat.Archived {
					return c.Invalid("Нельзя скрыть последнюю категорию")
				}
			case "accounts":
				active, err := h.Svc.Store.Accounts(ctx, uid)
				if err != nil {
					return err
				}
				if len(active) <= 1 && hasAccount(active, id) {
					return c.Invalid("Нельзя скрыть последний счёт")
				}
			}
		}
		ok, err := h.Svc.Store.SetArchived(ctx, table, uid, id, hide)
		if err != nil {
			return err
		}
		if !ok {
			return web.ErrNotFound
		}
		path := "/finance/" + table + "/" + strconv.FormatInt(id, 10)
		if hide {
			return c.Reply(web.Result{Toast: "Скрыто", Undo: path + "/show"})
		}
		return c.Reply(web.Result{Toast: "Возвращено"})
	}
}
