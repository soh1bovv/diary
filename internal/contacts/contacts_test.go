package contacts

import (
	"context"
	"database/sql"
	"math/rand/v2"
	"testing"

	"diary/internal/db"
)

func newUser(t *testing.T, d *sql.DB, name string) int64 {
	t.Helper()
	res, err := d.Exec(`INSERT INTO users(name, name_key, pass_hash, created_at) VALUES(?, ?, 'x', ?)`, name, name, db.Now())
	if err != nil {
		t.Fatal(err)
	}
	id, _ := res.LastInsertId()
	tx, _ := d.Begin()
	if err := InitUser(context.Background(), tx, id); err != nil {
		t.Fatal(err)
	}
	tx.Commit()
	return id
}

func TestSaveEditTagsLinks(t *testing.T) {
	ctx := context.Background()
	d := db.OpenTest(t)
	st := &Store{DB: d}
	uid := newUser(t, d, "a")
	tags, _ := st.Tags(ctx, uid)
	if len(tags) != len(DefaultTags) || tags[0].Name != "Друзья" {
		t.Fatalf("теги по умолчанию: %+v", tags)
	}
	school, friends := tags[1].ID, tags[0].ID

	misha, err := st.Save(ctx, uid, 0, Input{Name: "Миша", Phone: "+992 92 333 44 55", Description: "Одноклассник", TagIDs: []int64{school, friends}, Birthday: "03-14"})
	if err != nil {
		t.Fatal(err)
	}
	farhod, _ := st.Save(ctx, uid, 0, Input{Name: "Фарход", NewTag: "Спорт"})
	got, _ := st.Get(ctx, uid, farhod)
	if len(got.Tags) != 1 || got.Tags[0].Name != "Спорт" {
		t.Fatalf("новый тег не привязан: %+v", got.Tags)
	}
	// Правка: меняем описание, снимаем «Друзья», добавляем связь с Фарходом.
	if _, err := st.Save(ctx, uid, misha, Input{Name: "Миша", Description: "Одноклассник, сидели за одной партой", TagIDs: []int64{school}, NewLinkTo: farhod, NewLinkLabel: "одноклассник", Birthday: "03-14"}); err != nil {
		t.Fatal(err)
	}
	got, _ = st.Get(ctx, uid, misha)
	if got.Description != "Одноклассник, сидели за одной партой" || len(got.Tags) != 1 || got.Tags[0].ID != school {
		t.Fatalf("правка не сохранилась: %+v", got)
	}
	if len(got.Links) != 1 || got.Links[0].OtherName != "Фарход" || got.Links[0].Label != "одноклассник" {
		t.Fatalf("связь: %+v", got.Links)
	}
	if got.BirthdayText() != "14 марта" {
		t.Errorf("день рождения %q", got.BirthdayText())
	}
	// Удаление связи.
	st.Save(ctx, uid, misha, Input{Name: "Миша", RemoveLinks: []int64{got.Links[0].ID}})
	got, _ = st.Get(ctx, uid, misha)
	if len(got.Links) != 0 {
		t.Fatal("связь не удалилась")
	}
}

func TestSoftDeleteRestore(t *testing.T) {
	ctx := context.Background()
	d := db.OpenTest(t)
	st := &Store{DB: d}
	uid := newUser(t, d, "a")
	id, _ := st.Save(ctx, uid, 0, Input{Name: "Рустам"})
	if ok, _ := st.Delete(ctx, uid, id); !ok {
		t.Fatal("удаление не прошло")
	}
	if c, _ := st.Get(ctx, uid, id); c != nil {
		t.Fatal("удалённый контакт виден")
	}
	if all, _ := st.List(ctx, uid); len(all) != 0 {
		t.Fatal("удалённый контакт в списке")
	}
	if ok, _ := st.Restore(ctx, uid, id); !ok {
		t.Fatal("восстановление не прошло")
	}
	if c, _ := st.Get(ctx, uid, id); c == nil || c.Name != "Рустам" {
		t.Fatal("контакт не восстановился")
	}
}

func TestIsolation(t *testing.T) {
	ctx := context.Background()
	d := db.OpenTest(t)
	st := &Store{DB: d}
	a := newUser(t, d, "a")
	b := newUser(t, d, "b")
	aTags, _ := st.Tags(ctx, a)
	id, _ := st.Save(ctx, a, 0, Input{Name: "Секрет А", TagIDs: []int64{aTags[0].ID}})
	bID, _ := st.Save(ctx, b, 0, Input{Name: "Контакт Б", TagIDs: []int64{aTags[0].ID}, NewLinkTo: id})

	if c, _ := st.Get(ctx, b, id); c != nil {
		t.Fatal("Б видит контакт А")
	}
	if list, _ := st.List(ctx, b); len(list) != 1 || list[0].Name != "Контакт Б" {
		t.Fatalf("список Б: %+v", list)
	}
	cb, _ := st.Get(ctx, b, bID)
	if len(cb.Tags) != 0 {
		t.Fatal("Б привязал тег А")
	}
	if len(cb.Links) != 0 {
		t.Fatal("Б связал свой контакт с контактом А")
	}
	if _, err := st.Save(ctx, b, id, Input{Name: "Взлом"}); err == nil {
		t.Fatal("Б изменил контакт А")
	}
	if ok, _ := st.Delete(ctx, b, id); ok {
		t.Fatal("Б удалил контакт А")
	}
	if ok, _ := st.SetDescription(ctx, b, id, "x"); ok {
		t.Fatal("Б изменил описание контакта А")
	}
	ca, _ := st.Get(ctx, a, id)
	if ca.Name != "Секрет А" {
		t.Fatal("контакт А изменился")
	}
}

func TestFilterAndBirthday(t *testing.T) {
	all := []*Contact{
		{ID: 1, Name: "Андрей", Description: "Военный, друг", Tags: []Tag{{ID: 10}}},
		{ID: 2, Name: "Матвей", Description: "Адвокат"},
		{ID: 3, Name: "Рустам"},
	}
	tests := []struct {
		tag  int64
		q    string
		want int
	}{{0, "", 3}, {10, "", 1}, {0, "адвокат", 1}, {0, "РУСТ", 1}, {10, "матвей", 0}, {0, "друг", 1}}
	for _, tt := range tests {
		if got := Filter(all, tt.tag, tt.q); len(got) != tt.want {
			t.Errorf("Filter(%d,%q)=%d want %d", tt.tag, tt.q, len(got), tt.want)
		}
	}
	if CountNoNote(all) != 1 {
		t.Error("без заметки должен быть 1")
	}
	bd := []struct {
		d, m, want string
		ok         bool
	}{{"14", "3", "03-14", true}, {"", "", "", true}, {"29", "2", "02-29", true}, {"31", "4", "", false}, {"5", "", "", false}, {"0", "1", "", false}}
	for _, tt := range bd {
		got, err := ParseBirthday(tt.d, tt.m)
		if (err == nil) != tt.ok || got != tt.want {
			t.Errorf("ParseBirthday(%s,%s)=%q,%v", tt.d, tt.m, got, err)
		}
	}
}

func TestMemoryPick(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	all := []*Contact{
		{ID: 1, Name: "А", Description: "друг"},
		{ID: 2, Name: "Б"},
		{ID: 3, Name: "В", MemorySkip: true},
	}
	for i := 0; i < 20; i++ {
		if c := PickForMemory(all, 0, r); c.ID != 2 {
			t.Fatalf("сначала показываем тех, о ком ничего не записано: %d", c.ID)
		}
	}
	if c := PickForMemory(all, 2, r); c.ID != 1 {
		t.Fatalf("после «Пропустить» — другой: %d", c.ID)
	}
	q := PickQuiz(all, 0, r)
	if q == nil || q.Contact.ID != 1 {
		t.Fatal("викторина берёт только контакты с описанием")
	}
	if PickQuiz([]*Contact{{ID: 5}}, 0, r) != nil {
		t.Fatal("без описаний викторины нет")
	}
}
