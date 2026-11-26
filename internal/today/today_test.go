package today

import (
	"context"
	"testing"

	"diary/internal/db"
)

func TestOneMoodPerDay(t *testing.T) {
	ctx := context.Background()
	d := db.OpenTest(t)
	st := &Store{DB: d}
	res, _ := d.Exec(`INSERT INTO users(name, name_key, pass_hash, created_at) VALUES('a','a','x',?)`, db.Now())
	a, _ := res.LastInsertId()
	res, _ = d.Exec(`INSERT INTO users(name, name_key, pass_hash, created_at) VALUES('b','b','x',?)`, db.Now())
	b, _ := res.LastInsertId()

	st.SetMood(ctx, a, "2026-11-24", 3)
	st.SetMood(ctx, a, "2026-11-24", 5) // повторный клик меняет оценку
	var n int
	d.QueryRow(`SELECT COUNT(*) FROM mood_logs WHERE user_id = ?`, a).Scan(&n)
	if n != 1 {
		t.Fatalf("записей за день %d, ожидалась 1", n)
	}
	if v, _ := st.Mood(ctx, a, "2026-11-24"); v != 5 {
		t.Fatalf("оценка %d", v)
	}
	if v, _ := st.Mood(ctx, b, "2026-11-24"); v != 0 {
		t.Fatal("Б видит самочувствие А")
	}
	tests := []struct {
		scores []int
		want   int64
	}{{[]int{4, 4, 4, 3, 4, 4, 4, 4, 4, 4}, 39}, {[]int{5}, 50}, {[]int{3, 4}, 35}, {[]int{1, 2, 2}, 17}}
	for i, tt := range tests {
		uid := int64(100 + i)
		d.Exec(`INSERT INTO users(id, name, name_key, pass_hash, created_at) VALUES(?, ?, ?, 'x', ?)`, uid, uid, uid, db.Now())
		for j, s := range tt.scores {
			st.SetMood(ctx, uid, "2026-11-"+string(rune('1'+j/10))+string(rune('0'+j%10)), s)
		}
		got, ok, _ := st.MoodAvg(ctx, uid, "2026-11-01", "2026-12-01")
		if !ok || got != tt.want {
			t.Errorf("среднее %v: %d", tt.scores, got)
		}
	}
	if _, ok, _ := st.MoodAvg(ctx, a, "2026-10-01", "2026-11-01"); ok {
		t.Error("пустой месяц")
	}
}
