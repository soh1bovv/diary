package health

import (
	"context"
	"database/sql"
	"strings"
	"testing"
	"time"

	"diary/internal/db"
)

var dush, _ = time.LoadLocation("Asia/Dushanbe")

func day(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, dush) }

func newUser(t *testing.T, d *sql.DB, name string) int64 {
	res, err := d.Exec(`INSERT INTO users(name, name_key, pass_hash, created_at) VALUES(?, ?, 'x', ?)`, name, name, db.Now())
	if err != nil {
		t.Fatal(err)
	}
	id, _ := res.LastInsertId()
	return id
}

func TestDailyNorm(t *testing.T) {
	tests := []struct {
		name   string
		p      Profile
		weight int64
		want   int64
	}{
		{"макет: Кэтч–МакАрдл", Profile{Exists: true, HeightCM: 178, FatTenths: 180, Activity: 1550}, 76400, 2671},
		{"Миффлин, мужчина 30 лет", Profile{Exists: true, HeightCM: 178, BirthYear: 1996, Sex: "m", Activity: 1200}, 76400, 2078},
		{"Миффлин, женщина 30 лет", Profile{Exists: true, HeightCM: 165, BirthYear: 1996, Sex: "f", Activity: 1375}, 60000, 1815},
		{"нет профиля", Profile{}, 76400, 0},
		{"нет веса", Profile{Exists: true, FatTenths: 180, Activity: 1550}, 0, 0},
		{"не хватает данных", Profile{Exists: true, HeightCM: 178, Activity: 1550}, 76400, 0},
	}
	for _, tt := range tests {
		if got := DailyNorm(tt.p, tt.weight, 2026); got != tt.want {
			t.Errorf("%s: %d, ожидалось %d", tt.name, got, tt.want)
		}
	}
}

func TestWeekAggregates(t *testing.T) {
	ctx := context.Background()
	d := db.OpenTest(t)
	s := &Service{Store: &Store{DB: d}, Loc: dush}
	uid := newUser(t, d, "a")
	today := day(2026, 11, 24)
	// Шаги: 6 дней из 7 и запись вне недели.
	for i, v := range []int64{7000, 6500, 0, 8200, 6100, 7800} {
		s.Store.SetSteps(ctx, uid, ymd(today.AddDate(0, 0, -5+i)), v)
	}
	s.Store.SetSteps(ctx, uid, "2026-11-10", 99999)
	s.Store.SetSteps(ctx, uid, ymd(today), 6840) // повторная запись за день заменяет прежнюю
	w, err := s.StepsWeek(ctx, uid, today)
	if err != nil {
		t.Fatal(err)
	}
	if len(w.Days) != 7 || w.Has[0] || w.Last() != 6840 {
		t.Fatalf("неделя шагов: %+v", w)
	}
	// Среднее по дням с данными: (7000+6500+0+8200+6100+6840)/6.
	if got := w.Avg(); got != 5773 {
		t.Errorf("среднее шагов %d", got)
	}
	// Еда: два дня + сегодня; удалённая запись не считается.
	add := func(dd time.Time, kcal, p int64) int64 {
		id, err := s.Store.AddFood(ctx, uid, Food{EatenOn: ymd(dd), Meal: "lunch", Dish: "x", Kcal: kcal, ProteinG: p})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	add(day(2026, 11, 22), 2000, 70)
	add(day(2026, 11, 22), 300, 10)
	add(day(2026, 11, 23), 2380, 80)
	del := add(day(2026, 11, 23), 5000, 0)
	s.Store.SoftDelete(ctx, "food_entries", uid, del)
	add(today, 1380, 74)
	kcal, protein, err := s.FoodWeek(ctx, uid, today)
	if err != nil {
		t.Fatal(err)
	}
	if kcal.Values[4] != 2300 || kcal.Values[5] != 2380 || kcal.Last() != 1380 || protein.Values[4] != 80 {
		t.Fatalf("еда по дням: %v / %v", kcal.Values, protein.Values)
	}
	// Среднее без сегодняшнего незаконченного дня.
	if got := kcal.AvgExceptLast(); got != 2340 {
		t.Errorf("среднее ккал %d", got)
	}
	// Отмена удаления возвращает запись в итоги.
	s.Store.Restore(ctx, "food_entries", uid, del)
	kcal, _, _ = s.FoodWeek(ctx, uid, today)
	if kcal.Values[5] != 7380 {
		t.Errorf("после отмены %d", kcal.Values[5])
	}
}

func TestAvgDeficit(t *testing.T) {
	eaten := map[string][2]int64{"2026-11-01": {2340, 0}, "2026-11-02": {2340, 0}, "2026-11-04": {2000, 0}}
	from, to := day(2026, 11, 1), day(2026, 11, 5)
	tests := []struct {
		norm int64
		want int64
		ok   bool
	}{{2671, 444, true}, {2000, -227, true}, {0, 0, false}}
	for _, tt := range tests {
		got, ok := AvgDeficit(tt.norm, eaten, from, to)
		if got != tt.want || ok != tt.ok {
			t.Errorf("норма %d: %d %v", tt.norm, got, ok)
		}
	}
	if _, ok := AvgDeficit(2671, map[string][2]int64{}, from, to); ok {
		t.Error("без записей дефицита нет")
	}
	if DeficitText(331) != "Едите меньше, чем тратите — на 331 ккал в день" || !strings.HasPrefix(DeficitText(-120), "Едите больше") {
		t.Error("текст дефицита")
	}
}

func TestDeficitService(t *testing.T) {
	ctx := context.Background()
	d := db.OpenTest(t)
	s := &Service{Store: &Store{DB: d}, Loc: dush}
	uid := newUser(t, d, "a")
	s.Store.SaveProfile(ctx, uid, Profile{HeightCM: 178, FatTenths: 180, Activity: 1550})
	s.Store.SetWeight(ctx, uid, "2026-11-01", 76400)
	s.Store.AddFood(ctx, uid, Food{EatenOn: "2026-11-20", Meal: "lunch", Dish: "x", Kcal: 2340})
	s.Store.AddFood(ctx, uid, Food{EatenOn: "2026-11-24", Meal: "lunch", Dish: "x", Kcal: 100}) // сегодня не считается
	v, ok, err := s.Deficit(ctx, uid, day(2026, 11, 1), day(2026, 12, 1), day(2026, 11, 24))
	if err != nil || !ok || v != 331 {
		t.Fatalf("дефицит %d %v %v", v, ok, err)
	}
}

func TestCopyDayAndIsolation(t *testing.T) {
	ctx := context.Background()
	d := db.OpenTest(t)
	st := &Store{DB: d}
	a, b := newUser(t, d, "a"), newUser(t, d, "b")
	id, _ := st.AddFood(ctx, a, Food{EatenOn: "2026-11-23", Meal: "breakfast", Dish: "Овсянка с бананом", Kcal: 420, ProteinG: 14})
	st.AddFood(ctx, a, Food{EatenOn: "2026-11-23", Meal: "lunch", Dish: "Плов", Kcal: 780, ProteinG: 32})
	if n, _ := st.CopyDay(ctx, a, "2026-11-23", "2026-11-24"); n != 2 {
		t.Fatalf("скопировано %d", n)
	}
	if fs, _ := st.FoodDay(ctx, a, "2026-11-24"); len(fs) != 2 || fs[0].Dish != "Овсянка с бананом" {
		t.Fatalf("повтор вчерашнего: %+v", fs)
	}
	// Б не копирует и не видит еду А.
	if n, _ := st.CopyDay(ctx, b, "2026-11-23", "2026-11-24"); n != 0 {
		t.Fatal("Б скопировал еду А")
	}
	if fs, _ := st.FoodDay(ctx, b, "2026-11-23"); len(fs) != 0 {
		t.Fatal("Б видит еду А")
	}
	if f, _ := st.GetFood(ctx, b, id); f != nil {
		t.Fatal("Б открыл запись А")
	}
	if ok, _ := st.UpdateFood(ctx, b, id, Food{EatenOn: "2026-11-23", Meal: "lunch", Dish: "x"}); ok {
		t.Fatal("Б изменил запись А")
	}
	if ok, _ := st.SoftDelete(ctx, "food_entries", b, id); ok {
		t.Fatal("Б удалил запись А")
	}
	st.SetWeight(ctx, a, "2026-11-24", 76400)
	st.SetSteps(ctx, a, "2026-11-24", 6840)
	st.SaveProfile(ctx, a, Profile{HeightCM: 178, Activity: 1550, FatTenths: 180})
	st.AddFavorite(ctx, a, "Кофе с молоком", 80, 3)
	if w, _ := st.LastWeight(ctx, b, "2026-12-01"); w != 0 {
		t.Fatal("Б видит вес А")
	}
	if ss, _ := st.Steps(ctx, b, "2026-11-01", "2026-12-01"); len(ss) != 0 {
		t.Fatal("Б видит шаги А")
	}
	if p, _ := st.Profile(ctx, b); p.Exists {
		t.Fatal("Б видит профиль А")
	}
	favs, _ := st.Favorites(ctx, a)
	if fb, _ := st.Favorites(ctx, b); len(fb) != 0 {
		t.Fatal("Б видит избранное А")
	}
	if f, _ := st.Favorite(ctx, b, favs[0].ID); f != nil {
		t.Fatal("Б открыл избранное А")
	}
	// Повторное добавление того же блюда в избранное не плодит дубли.
	st.AddFavorite(ctx, a, "Кофе с молоком", 80, 3)
	if favs, _ := st.Favorites(ctx, a); len(favs) != 1 {
		t.Fatal("дубль в избранном")
	}
}

func TestChartsEdgeCases(t *testing.T) {
	empty := LineChart(nil, "Вес", false)
	if strings.Contains(string(empty), "<circle") || strings.Contains(string(empty), "NaN") {
		t.Error("пустая линия")
	}
	one := string(LineChart([]int64{76400}, "Вес", false))
	if !strings.Contains(one, "<circle") || strings.Contains(one, "polyline") || strings.Contains(one, "NaN") {
		t.Error("одна точка — только кружок")
	}
	flat := string(LineChart([]int64{76400, 76400}, "Вес", true))
	if strings.Contains(flat, "NaN") || strings.Contains(flat, "Inf") {
		t.Error("ровная линия")
	}
	bars := string(BarChart([]Bar{{Label: "Пн"}, {Label: "Вт", Value: 0}}, 0, "Шаги"))
	if strings.Contains(bars, "NaN") || strings.Contains(bars, "Inf") || strings.Count(bars, `class="bar"`) != 2 {
		t.Error("столбики на нулях")
	}
	b := string(BarChart([]Bar{{Label: "Пн", Value: 100, Tip: `<script>`}}, 50, "x"))
	if strings.Contains(b, "<script>") || !strings.Contains(b, "stroke-dasharray") {
		t.Error("экранирование подсказки или пунктир нормы")
	}
}

func TestParseKgAndMeal(t *testing.T) {
	tests := []struct {
		in   string
		want int64
		ok   bool
	}{{"76,4", 76400, true}, {"78", 78000, true}, {"76.45", 76450, true}, {"", 0, false}, {"0", 0, false}, {"abc", 0, false}, {"600", 0, false}}
	for _, tt := range tests {
		got, ok := ParseKg(tt.in)
		if got != tt.want || ok != tt.ok {
			t.Errorf("ParseKg(%q)=%d,%v", tt.in, got, ok)
		}
	}
	for h, want := range map[int]string{7: "breakfast", 13: "lunch", 19: "dinner", 23: "snack", 3: "snack"} {
		if MealByHour(h) != want {
			t.Errorf("MealByHour(%d)", h)
		}
	}
}
