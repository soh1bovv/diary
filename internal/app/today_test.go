package app

import (
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestTodayHTTP(t *testing.T) {
	ta := newTestApp(t)
	// 22:30 по Душанбе 24 ноября = 17:30 UTC.
	now := time.Date(2026, 11, 24, 17, 30, 0, 0, time.UTC)
	ta.Server.NowFunc = func() time.Time { return now }
	a, _ := ta.signup(t, "Аня")
	b, _ := ta.signup(t, "Боря")

	_, body := a.get("/today")
	for _, s := range []string{"Вторник, 24 ноября", "Добрый вечер", "Быстро добавить", "Сегодня трат нет", "Ноябрь в цифрах", "В этом месяце данных нет"} {
		if !strings.Contains(body, s) {
			t.Errorf("на «Сегодня» нет %q", s)
		}
	}
	var food string
	ta.DB.QueryRow(`SELECT c.id FROM categories c JOIN users u ON u.id = c.user_id WHERE u.name='Аня' AND c.name='Еда'`).Scan(&food)
	// Трата без даты — «сегодня» по Душанбе, а не по UTC.
	a.post("/finance/tx", url.Values{"kind": {"expense"}, "amount": {"10"}, "category": {food}, "note": {"Лепёшка"}})
	a.post("/finance/tx", url.Values{"kind": {"expense"}, "amount": {"55"}, "category": {food}, "note": {"Обед в столовой"}})
	a.post("/finance/tx", url.Values{"kind": {"expense"}, "amount": {"999"}, "category": {food}, "date": {"2026-11-23"}, "note": {"Вчерашнее"}})
	var day string
	ta.DB.QueryRow(`SELECT occurred_on FROM transactions WHERE note = 'Лепёшка'`).Scan(&day)
	if day != "2026-11-24" {
		t.Fatalf("дата траты %s, ожидалась 2026-11-24", day)
	}
	_, body = a.get("/today")
	if !strings.Contains(body, "65 сом.") || !strings.Contains(body, "Лепёшка") || strings.Contains(body, "Вчерашнее") {
		t.Fatal("итог трат за день")
	}
	// Шесть трат — показываются пять и ссылка на остальные.
	for i := 0; i < 4; i++ {
		a.post("/finance/tx", url.Values{"kind": {"expense"}, "amount": {"1"}, "category": {food}})
	}
	if _, body = a.get("/today"); !strings.Contains(body, "ещё 1") {
		t.Fatal("не больше 5 строк")
	}
	// Самочувствие: один на день, повторный клик меняет.
	a.post("/today/mood", url.Values{"score": {"3"}})
	a.post("/today/mood", url.Values{"score": {"4"}})
	_, body = a.get("/today")
	if !strings.Contains(body, `aria-pressed="true" aria-label="Самочувствие 4 из 5"`) {
		t.Fatal("выбранная оценка")
	}
	if code, _ := a.post("/today/mood", url.Values{"score": {"7"}}); code != 422 {
		t.Fatal("оценка вне 1–5")
	}
	// После полуночи по Душанбе наступили новые сутки: трат сегодня нет.
	now = time.Date(2026, 11, 24, 19, 5, 0, 0, time.UTC)
	if _, body = a.get("/today"); !strings.Contains(body, "Среда, 25 ноября") || !strings.Contains(body, "Сегодня трат нет") || !strings.Contains(body, "Доброй ночи") {
		t.Fatal("граница суток по DIARY_TZ")
	}
	// «Ноябрь в цифрах» видит траты месяца.
	if !strings.Contains(body, "Остаток по деньгам") {
		t.Fatal("месяц в цифрах")
	}
	// Б не видит данных А.
	if _, body := b.get("/today"); strings.Contains(body, "Лепёшка") || strings.Contains(body, "Остаток по деньгам") {
		t.Fatal("Б видит «Сегодня» А")
	}
}
