package export

import (
	"errors"
	"net/http"
	"os"
	"strings"
	"time"

	"diary/internal/web"
)

// MaxUpload — лимит размера загружаемой копии.
const MaxUpload = 512 << 20

// Handlers — экран «Данные».
type Handlers struct{ Svc *Service }

// Register подключает маршруты.
func Register(s *web.Server, svc *Service) *Handlers {
	h := &Handlers{Svc: svc}
	s.AllowBigBody("/data/restore", MaxUpload)
	s.Handle("GET /data", h.page)
	s.Handle("GET /data/export.zip", h.zip)
	s.Handle("GET /data/backup.db", h.backup)
	s.Handle("POST /data/restore", h.upload)
	s.Handle("POST /data/restore/confirm", h.confirm)
	s.Handle("POST /data/restore/cancel", h.cancel)
	return h
}

// PageView — экран «Данные».
type PageView struct {
	Plan     *Plan
	Error    string
	Restored bool
	Tables   []TableName
}

// TableName — подпись таблицы для плана восстановления.
type TableName struct {
	Key, Name string
}

// TableNames — понятные названия таблиц.
var TableNames = []TableName{
	{"transactions", "Траты и доходы"}, {"contacts", "Контакты"}, {"debts", "Долги"}, {"debt_repayments", "Возвраты долгов"},
	{"subscriptions", "Подписки"}, {"loans", "Кредиты"}, {"loan_payments", "Платежи по кредитам"}, {"deposits", "Депозиты"},
	{"food_entries", "Записи о еде"}, {"weight_logs", "Взвешивания"}, {"step_logs", "Шаги"}, {"mood_logs", "Самочувствие"},
	{"favorite_foods", "Избранная еда"}, {"tags", "Теги"}, {"accounts", "Счета"}, {"categories", "Категории"},
}

func view(v PageView) web.View {
	v.Tables = TableNames
	return web.View{Title: "Данные", Subtitle: "Выгрузка, резервная копия и восстановление", Data: v}
}

func (h *Handlers) page(c *web.Ctx) error {
	return c.Page("data/page", view(PageView{Restored: c.R.URL.Query().Get("restored") == "1"}))
}

func stamp() string { return time.Now().Format("2006-01-02") }

func (h *Handlers) zip(c *web.Ctx) error {
	c.W.Header().Set("Content-Type", "application/zip")
	c.W.Header().Set("Content-Disposition", `attachment; filename="diary-`+stamp()+`.zip"`)
	c.W.Header().Set("Cache-Control", "no-store")
	return h.Svc.WriteZIP(c.Context(), c.W, c.UID())
}

func (h *Handlers) backup(c *web.Ctx) error {
	path, err := h.Svc.Backup(c.Context(), c.UID())
	if err != nil {
		return err
	}
	defer os.Remove(path)
	c.W.Header().Set("Content-Type", "application/vnd.sqlite3")
	c.W.Header().Set("Content-Disposition", `attachment; filename="diary-backup-`+stamp()+`.db"`)
	c.W.Header().Set("Cache-Control", "no-store")
	http.ServeFile(c.W, c.R, path)
	return nil
}

func (h *Handlers) upload(c *web.Ctx) error {
	if err := c.R.ParseMultipartForm(32 << 20); err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			return c.Page("data/page", view(PageView{Error: "Файл слишком большой"}))
		}
		return c.Page("data/page", view(PageView{Error: "Выберите файл резервной копии"}))
	}
	f, _, err := c.R.FormFile("file")
	if err != nil {
		return c.Page("data/page", view(PageView{Error: "Выберите файл резервной копии"}))
	}
	defer f.Close()
	tmp, err := os.CreateTemp(h.Svc.TmpDir, "upload-*")
	if err != nil {
		if err := os.MkdirAll(h.Svc.TmpDir, 0o700); err != nil {
			return err
		}
		if tmp, err = os.CreateTemp(h.Svc.TmpDir, "upload-*"); err != nil {
			return err
		}
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	if _, err := tmp.ReadFrom(f); err != nil {
		return err
	}
	plan, err := h.Svc.Prepare(c.Context(), tmp, c.User.Name)
	if err != nil {
		if isUserErr(err) {
			return c.Page("data/page", view(PageView{Error: err.Error()}))
		}
		return err
	}
	return c.Page("data/page", view(PageView{Plan: plan}))
}

func isUserErr(err error) bool {
	if errors.Is(err, ErrBadBackup) {
		return true
	}
	s := err.Error()
	return strings.HasPrefix(s, "В копии") || strings.HasPrefix(s, "Копия") || strings.HasPrefix(s, "Загруженная")
}

func (h *Handlers) confirm(c *web.Ctx) error {
	if c.Form("agree") != "1" {
		return c.Page("data/page", view(PageView{Error: "Подтвердите, что текущие данные будут заменены"}))
	}
	if _, err := h.Svc.Restore(c.Context(), c.Form("token"), c.UID(), c.User.Name); err != nil {
		if isUserErr(err) {
			return c.Page("data/page", view(PageView{Error: err.Error()}))
		}
		return err
	}
	return c.Redirect("/data?restored=1")
}

func (h *Handlers) cancel(c *web.Ctx) error {
	h.Svc.DiscardPrepared(c.Form("token"))
	return c.Redirect("/data")
}
