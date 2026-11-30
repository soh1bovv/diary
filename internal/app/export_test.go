package app

import (
	"archive/zip"
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"diary/internal/contacts"
	"diary/internal/db"
	"diary/internal/export"
)

func demoID(t *testing.T, d *sql.DB) int64 {
	var id int64
	if err := d.QueryRow(`SELECT id FROM users WHERE name = ?`, DemoName).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// normalized — данные пользователя без id и ссылок (они меняются при восстановлении), отсортированные.
func normalized(t *testing.T, svc *export.Service, uid int64) map[string][]string {
	snap, tables, _, err := svc.Snapshot(context.Background(), uid)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string][]string{}
	for _, tb := range tables {
		var rows []string
		for _, r := range snap.Tables[tb.Name] {
			var keys []string
			for k := range r {
				if k == "id" || k == "user_id" || tb.FKs[k] != "" {
					continue
				}
				keys = append(keys, k)
			}
			sort.Strings(keys)
			var b strings.Builder
			for _, k := range keys {
				fmt.Fprintf(&b, "%s=%v;", k, r[k])
			}
			rows = append(rows, b.String())
		}
		sort.Strings(rows)
		out[tb.Name] = rows
	}
	return out
}

func compare(t *testing.T, want, got map[string][]string) {
	t.Helper()
	for name, rows := range want {
		if strings.Join(rows, "\n") != strings.Join(got[name], "\n") {
			t.Errorf("таблица %s: было %d строк, стало %d", name, len(rows), len(got[name]))
		}
	}
}

func TestBackupRestoreRoundTrip(t *testing.T) {
	ctx := context.Background()
	ta := newTestApp(t)
	if err := Seed(ctx, ta.App); err != nil {
		t.Fatal(err)
	}
	demo := demoID(t, ta.DB)
	// Второй пользователь со своими данными.
	other, _ := ta.Auth.CreateUser(ctx, "Боря", "password123")
	ta.Contacts.Save(ctx, other.ID, 0, contacts.Input{Name: "Секретный контакт Бори"})
	otherBefore := normalized(t, ta.Export, other.ID)
	before := normalized(t, ta.Export, demo)
	if len(before["transactions"]) < 10 || len(before["contacts"]) != 7 || len(before["debt_repayments"]) != 1 {
		t.Fatalf("демо-данные неполные: %d трат, %d контактов", len(before["transactions"]), len(before["contacts"]))
	}

	path, err := ta.Export.Backup(ctx, demo)
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(path)
	// В копии только данные demo, без пароля и сессий.
	bk, _ := db.Open(path)
	var users, foreign int
	var hash string
	bk.QueryRow(`SELECT COUNT(*), MAX(pass_hash) FROM users`).Scan(&users, &hash)
	bk.QueryRow(`SELECT COUNT(*) FROM contacts WHERE name LIKE 'Секретный%'`).Scan(&foreign)
	bk.Close()
	if users != 1 || hash != "" || foreign != 0 {
		t.Fatalf("в копии чужие данные или пароль: users=%d hash=%q чужих контактов=%d", users, hash, foreign)
	}

	// 1. Восстановление на этом же компьютере после порчи данных.
	ta.DB.Exec(`DELETE FROM debt_repayments WHERE user_id = ?`, demo)
	ta.DB.Exec(`UPDATE contacts SET name = 'Испорчено' WHERE user_id = ?`, demo)
	f, _ := os.Open(path)
	plan, err := ta.Export.Prepare(ctx, f, DemoName)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	if plan.UserName != DemoName || plan.Counts["contacts"] != 7 {
		t.Fatalf("план: %+v", plan)
	}
	saved, err := ta.Export.Restore(ctx, plan.Token, demo, DemoName)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(saved); err != nil {
		t.Fatal("перед заменой не сохранена копия текущей базы")
	}
	compare(t, before, normalized(t, ta.Export, demo))
	compare(t, otherBefore, normalized(t, ta.Export, other.ID))

	// 2. Восстановление на «другом компьютере»: новая база, тот же пользователь с другим паролем.
	tb := newTestApp(t)
	u, _ := tb.Auth.CreateUser(ctx, "Новый", "password456")
	f, _ = os.Open(path)
	plan, err = tb.Export.Prepare(ctx, f, "Новый")
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tb.Export.Restore(ctx, plan.Token, u.ID, "Новый"); err != nil {
		t.Fatal(err)
	}
	compare(t, before, normalized(t, tb.Export, u.ID))
	// Связи между записями сохранились: долг Миши с возвратом, связь «Фарход · одноклассник».
	ds, _ := tb.Finance.Store.Debts(ctx, u.ID, 0)
	repaid := false
	for _, d := range ds {
		if d.ContactName == "Миша" && d.Repaid == 20000 {
			repaid = true
		}
	}
	if !repaid {
		t.Error("возврат долга потерял связь с долгом")
	}
	list, _ := tb.Contacts.List(ctx, u.ID)
	for _, c := range list {
		if c.Name == "Миша" {
			full, _ := tb.Contacts.Get(ctx, u.ID, c.ID)
			if len(full.Links) != 1 || full.Links[0].OtherName != "Фарход" || len(full.Tags) != 2 {
				t.Errorf("связи и теги Миши: %+v %+v", full.Links, full.Tags)
			}
		}
	}

	// 3. Мусор вместо копии.
	junk := filepath.Join(t.TempDir(), "junk.db")
	os.WriteFile(junk, []byte("не база"), 0o600)
	f, _ = os.Open(junk)
	defer f.Close()
	if _, err := tb.Export.Prepare(ctx, f, "x"); err == nil {
		t.Error("мусорный файл принят как копия")
	}
}

func TestExportOnlyCurrentUser(t *testing.T) {
	ctx := context.Background()
	ta := newTestApp(t)
	Seed(ctx, ta.App)
	other, _ := ta.Auth.CreateUser(ctx, "Боря", "password123")
	ta.Contacts.Save(ctx, other.ID, 0, contacts.Input{Name: "Контакт Бори"})

	var buf bytes.Buffer
	if err := ta.Export.WriteZIP(ctx, &buf, other.ID); err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	var all strings.Builder
	files := map[string]bool{}
	for _, f := range zr.File {
		files[f.Name] = true
		rc, _ := f.Open()
		b, _ := io.ReadAll(rc)
		rc.Close()
		all.Write(b)
	}
	for _, need := range []string{"snapshot.json", "contacts.csv", "transactions.csv", "accounts.csv"} {
		if !files[need] {
			t.Errorf("в архиве нет %s", need)
		}
	}
	s := all.String()
	if !strings.Contains(s, "Контакт Бори") {
		t.Error("в экспорте нет своих данных")
	}
	for _, leak := range []string{"Миша", "Клавиатура", "Ориёнбонк", "Овсянка", "pass_hash", "$2a$"} {
		if strings.Contains(s, leak) {
			t.Errorf("в экспорте Бори есть чужое или секретное: %q", leak)
		}
	}
}

func TestDailyBackupKeeps7(t *testing.T) {
	ctx := context.Background()
	ta := newTestApp(t)
	day := time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC)
	for i := 0; i < 10; i++ {
		made, err := ta.Export.Daily(ctx, day.AddDate(0, 0, i), 7)
		if err != nil || !made {
			t.Fatalf("день %d: %v %v", i, made, err)
		}
		// Повторный запуск в тот же день копию не делает.
		if made, _ := ta.Export.Daily(ctx, day.AddDate(0, 0, i), 7); made {
			t.Fatal("вторая копия за день")
		}
	}
	ents, _ := os.ReadDir(ta.Export.BackupDir)
	var names []string
	for _, e := range ents {
		names = append(names, e.Name())
	}
	if len(names) != 7 || names[0] != "auto-2026-11-04.db" || names[6] != "auto-2026-11-10.db" {
		t.Fatalf("копии: %v", names)
	}
}

func TestDataHTTP(t *testing.T) {
	ctx := context.Background()
	ta := newTestApp(t)
	a, uid := ta.signup(t, "Аня")
	ta.Contacts.Save(ctx, uid, 0, contacts.Input{Name: "Миша", Description: "Одноклассник"})
	if code, body := a.get("/data"); code != 200 || !strings.Contains(body, "Скачать резервную копию") {
		t.Fatal("экран «Данные»")
	}
	res, _ := a.hc.Get(a.base + "/data/export.zip")
	b, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.Header.Get("Content-Type") != "application/zip" || len(b) < 100 {
		t.Fatal("ZIP")
	}
	res, _ = a.hc.Get(a.base + "/data/backup.db")
	backup, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if !bytes.HasPrefix(backup, []byte("SQLite format 3")) {
		t.Fatal("резервная копия не SQLite")
	}
	// Портим данные, загружаем копию, подтверждаем.
	ta.DB.Exec(`DELETE FROM contacts`)
	a.get("/data")
	var form bytes.Buffer
	w := multipart.NewWriter(&form)
	w.WriteField("csrf", a.csrf)
	fw, _ := w.CreateFormFile("file", "diary.db")
	fw.Write(backup)
	w.Close()
	req, _ := http.NewRequest("POST", a.base+"/data/restore", &form)
	req.Header.Set("Content-Type", w.FormDataContentType())
	res, err := a.hc.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	page, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if !strings.Contains(string(page), "Текущие данные будут заменены") {
		t.Fatalf("нет подтверждения замены: %d", res.StatusCode)
	}
	token := regexp.MustCompile(`name="token" value="([0-9a-f]{64})"`).FindStringSubmatch(string(page))
	if token == nil {
		t.Fatal("нет токена")
	}
	// Без галочки не заменяется.
	if _, body := a.postForm("/data/restore/confirm", map[string][]string{"token": {token[1]}}); !strings.Contains(body, "Подтвердите") {
		t.Fatal("замена без подтверждения")
	}
	if _, body := a.postForm("/data/restore/confirm", map[string][]string{"token": {token[1]}, "agree": {"1"}}); !strings.Contains(body, "Данные восстановлены") {
		t.Fatal("восстановление")
	}
	if _, body := a.get("/contacts"); !strings.Contains(body, "Миша") {
		t.Fatal("контакт не вернулся")
	}
	// Чужой или выдуманный токен.
	if _, body := a.postForm("/data/restore/confirm", map[string][]string{"token": {"../../etc/passwd"}, "agree": {"1"}}); !strings.Contains(body, "не резервная копия") {
		t.Fatal("токен не проверяется")
	}
}

// Демо-данные дают остатки счетов из макета: «Карта 4 870 сом.», «Наличные 1 250 сом.», «320 $».
func TestSeedBalancesMatchMockup(t *testing.T) {
	ctx := context.Background()
	ta := newTestApp(t)
	if err := Seed(ctx, ta.App); err != nil {
		t.Fatal(err)
	}
	bs, err := ta.Finance.Balances(ctx, demoID(t, ta.DB))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int64{"Карта": 487000, "Наличные": 125000, "Доллары": 32000}
	for _, b := range bs {
		if b.Balance != want[b.Name] {
			t.Errorf("%s: %d, ожидалось %d", b.Name, b.Balance, want[b.Name])
		}
	}
}
