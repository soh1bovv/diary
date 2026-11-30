package workouts

import (
	"context"
	"testing"

	"diary/internal/db"
)

func TestTextsAndParsing(t *testing.T) {
	tests := []struct{ got, want string }{
		{KgText(60000), "60"}, {KgText(62500), "62,5"}, {KmText(5200), "5,2"}, {KmText(0), "0,0"},
		{DurationText(45), "45 мин"}, {DurationText(60), "1 ч"}, {DurationText(90), "1 ч 30 мин"}, {DurationText(0), ""},
		{Set{Reps: 10, WeightG: 60000}.Label(), "10 × 60 кг"}, {Set{Reps: 12}.Label(), "12 × свой вес"},
		{VolumeText(12450000), "12 450 кг"},
	}
	for _, tt := range tests {
		if tt.got != tt.want {
			t.Errorf("%q, ожидалось %q", tt.got, tt.want)
		}
	}
	kg := []struct {
		in   string
		want int64
		ok   bool
	}{{"60", 60000, true}, {"62,5", 62500, true}, {"", 0, true}, {"abc", 0, false}, {"2000", 0, false}}
	for _, k := range kg {
		if g, ok := ParseKg(k.in); g != k.want || ok != k.ok {
			t.Errorf("ParseKg(%q)=%d,%v", k.in, g, ok)
		}
	}
	if m, ok := ParseKm("5,2"); !ok || m != 5200 {
		t.Errorf("ParseKm=%d", m)
	}
}

func TestWorkoutSummaryAndProgress(t *testing.T) {
	w := &Workout{DoneOn: "2026-11-20", DurationMin: 50, Sets: []Set{
		{ExerciseID: 1, Exercise: "Жим лёжа", Reps: 10, WeightG: 60000, DoneOn: "2026-11-20"},
		{ExerciseID: 1, Exercise: "Жим лёжа", Reps: 8, WeightG: 65000, DoneOn: "2026-11-20"},
		{ExerciseID: 2, Exercise: "Подтягивания", Reps: 12, DoneOn: "2026-11-20"},
	}, Cardio: []Cardio{{Kind: "Бег", DurationMin: 20, DistanceM: 3500}}}
	if gs := w.Groups(); len(gs) != 2 || len(gs[0].Sets) != 2 || gs[1].Name != "Подтягивания" {
		t.Fatalf("группы: %+v", gs)
	}
	if w.Volume() != 10*60000+8*65000 {
		t.Errorf("тоннаж %d", w.Volume())
	}
	if got := w.Name(); got != "Жим лёжа, Подтягивания, Бег" {
		t.Errorf("название %q", got)
	}
	if got := w.Summary(); got != "50 мин · 2 упражнения · 3 подхода · бег 3,5 км" {
		t.Errorf("сводка %q", got)
	}
	empty := &Workout{}
	if empty.Name() != "Тренировка" || empty.Summary() != "Пока ничего не записано" {
		t.Error("пустая тренировка")
	}
	st := Stats([]*Workout{w, {DoneOn: "2026-11-20", Cardio: []Cardio{{Kind: "Ходьба", DurationMin: 30, DistanceM: 2000}}}, {DoneOn: "2026-11-21"}})
	if st.Count != 3 || st.Days != 2 || st.Minutes != 80 || st.DistanceM != 5500 {
		t.Errorf("сводка месяца %+v", st)
	}
	// Прогресс: лучший подход дня — наибольший вес, при равенстве — больше повторов.
	p := ExerciseProgress([]Set{
		{Reps: 10, WeightG: 60000, DoneOn: "2026-11-24"}, {Reps: 6, WeightG: 70000, DoneOn: "2026-11-24"},
		{Reps: 8, WeightG: 60000, DoneOn: "2026-11-10"}, {Reps: 10, WeightG: 60000, DoneOn: "2026-11-10"},
	})
	if len(p) != 2 || p[0].Day != "2026-11-10" || p[0].Best.Reps != 10 || p[1].Best.WeightG != 70000 || p[1].Sets != 2 {
		t.Fatalf("прогресс %+v", p)
	}
}

func TestStoreAndIsolation(t *testing.T) {
	ctx := context.Background()
	d := db.OpenTest(t)
	st := &Store{DB: d}
	user := func(name string) int64 {
		res, _ := d.Exec(`INSERT INTO users(name, name_key, pass_hash, created_at) VALUES(?, ?, 'x', ?)`, name, name, db.Now())
		id, _ := res.LastInsertId()
		tx, _ := d.Begin()
		if err := InitUser(ctx, tx, id); err != nil {
			t.Fatal(err)
		}
		tx.Commit()
		return id
	}
	a, b := user("a"), user("b")
	exs, _ := st.Exercises(ctx, a)
	if len(exs) != len(DefaultExercises) {
		t.Fatalf("упражнений %d", len(exs))
	}
	wid, _, err := st.Save(ctx, a, 0, Workout{DoneOn: "2026-11-24", Title: "Грудь", DurationMin: 50})
	if err != nil {
		t.Fatal(err)
	}
	bench := exs[0].ID
	if n, _ := st.AddSets(ctx, a, wid, bench, 3, 10, 60000); n != 3 {
		t.Fatalf("подходов добавлено %d", n)
	}
	// Повторное название упражнения без учёта регистра не создаёт дубль.
	id1, _ := st.EnsureExercise(ctx, a, "Махи гирей")
	id2, _ := st.EnsureExercise(ctx, a, "махи ГИРЕЙ")
	if id1 != id2 {
		t.Fatal("дубль упражнения")
	}
	st.AddCardio(ctx, a, wid, Cardio{Kind: "Бег", DurationMin: 20, DistanceM: 3000})
	w, _ := st.Get(ctx, a, wid)
	if len(w.Sets) != 3 || len(w.Cardio) != 1 {
		t.Fatalf("тренировка: %d подходов, %d кардио", len(w.Sets), len(w.Cardio))
	}
	// Удаление подхода и отмена.
	st.SoftDelete(ctx, "workout_sets", a, w.Sets[0].ID)
	if w2, _ := st.Get(ctx, a, wid); len(w2.Sets) != 2 {
		t.Fatal("удалённый подход виден")
	}
	st.Restore(ctx, "workout_sets", a, w.Sets[0].ID)
	// Удалённая тренировка пропадает из списка вместе с подходами.
	st.SoftDelete(ctx, "workouts", a, wid)
	if ws, _ := st.List(ctx, a, "2026-11-01", "2026-12-01"); len(ws) != 0 {
		t.Fatal("удалённая тренировка в списке")
	}
	if sets, _ := st.AllSets(ctx, a); len(sets) != 0 {
		t.Fatal("подходы удалённой тренировки учитываются в прогрессе")
	}
	st.Restore(ctx, "workouts", a, wid)

	// Изоляция.
	bExs, _ := st.Exercises(ctx, b)
	if got, _ := st.Get(ctx, b, wid); got != nil {
		t.Fatal("Б видит тренировку А")
	}
	if ws, _ := st.List(ctx, b, "2000-01-01", "3000-01-01"); len(ws) != 0 {
		t.Fatal("Б видит тренировки А в списке")
	}
	if n, _ := st.AddSets(ctx, b, wid, bExs[0].ID, 1, 1, 0); n != 0 {
		t.Fatal("Б добавил подход в тренировку А")
	}
	bw, _, _ := st.Save(ctx, b, 0, Workout{DoneOn: "2026-11-24"})
	if n, _ := st.AddSets(ctx, b, bw, bench, 1, 1, 0); n != 0 {
		t.Fatal("Б использовал упражнение А")
	}
	if id, _ := st.AddCardio(ctx, b, wid, Cardio{Kind: "x", DurationMin: 1}); id != 0 {
		t.Fatal("Б добавил кардио в тренировку А")
	}
	if _, ok, _ := st.Save(ctx, b, wid, Workout{DoneOn: "2026-11-01"}); ok {
		t.Fatal("Б изменил тренировку А")
	}
	if ok, _ := st.SoftDelete(ctx, "workouts", b, wid); ok {
		t.Fatal("Б удалил тренировку А")
	}
	if e, _ := st.Exercise(ctx, b, bench); e != nil {
		t.Fatal("Б видит упражнение А")
	}
}
