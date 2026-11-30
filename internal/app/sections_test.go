package app

import (
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestHideSections(t *testing.T) {
	ta := newTestApp(t)
	ta.Server.NowFunc = func() time.Time { return time.Date(2026, 11, 24, 8, 0, 0, 0, time.UTC) }
	a, _ := ta.signup(t, "Аня")
	b, _ := ta.signup(t, "Боря")
	a.post("/contacts", url.Values{"name": {"Миша"}})
	cid := ta.firstContactID(t)
	a.post("/finance/debts", url.Values{"contact": {cid}, "direction": {"they_owe_me"}, "amount": {"500"}, "borrowed": {"2026-11-12"}})
	a.post("/finance/deposits", url.Values{"bank": {"Эсхата"}, "amount": {"500"}, "rate": {"4"}, "term": {"6"}})

	if _, body := a.get("/settings"); !strings.Contains(body, "Депозиты") || !strings.Contains(body, "Тренировки") {
		t.Fatal("экран настроек")
	}
	for _, key := range []string{"loans", "deposits", "debts", "workouts"} {
		if code, body := a.post("/settings/sections/"+key, url.Values{"hidden": {"1"}}); code != 200 || !strings.Contains(body, "/settings/sections/"+key+"/show") {
			t.Fatalf("убрать %s: %d %s", key, code, body)
		}
	}
	if code, _ := a.post("/settings/sections/unknown", url.Values{"hidden": {"1"}}); code != 404 {
		t.Fatal("неизвестный раздел")
	}
	_, today := a.get("/today")
	for _, s := range []string{`href="/finance/loans"`, `href="/finance/debts"`, `href="/workouts"`, `data-dialog="/finance/debts/new"`, `data-dialog="/workouts/new"`} {
		if strings.Contains(today, s) {
			t.Errorf("раздел не убран: %s", s)
		}
	}
	if _, body := a.get("/finance/income"); strings.Contains(body, "Всего на депозитах") {
		t.Error("депозиты на «Доходах»")
	}
	if _, body := a.get("/contacts/" + cid); strings.Contains(body, "Все долги") {
		t.Error("долги на карточке контакта")
	}
	_, month := a.get("/month?month=2026-11")
	if strings.Contains(month, "Мне должны") || strings.Contains(month, `data-feed-filter="debts"`) || strings.Contains(month, `data-feed-filter="workouts"`) || strings.Contains(month, "дали в долг") {
		t.Error("долги или тренировки в «Итогах месяца»")
	}
	// Данные не удалены: страница долгов по прямой ссылке открывается, долг на месте.
	if _, body := a.get("/finance/debts"); !strings.Contains(body, "Миша") {
		t.Error("скрытие раздела удалило данные")
	}
	// У другого пользователя всё на месте.
	if _, body := b.get("/today"); !strings.Contains(body, `href="/finance/loans"`) || !strings.Contains(body, `href="/workouts"`) {
		t.Error("настройки одного пользователя повлияли на другого")
	}
	// Вернуть.
	a.post("/settings/sections/debts", url.Values{"hidden": {"0"}})
	a.post("/settings/sections/deposits/show", nil)
	if _, body := a.get("/contacts/" + cid); !strings.Contains(body, "Все долги") {
		t.Error("долги не вернулись")
	}
	if _, body := a.get("/finance/income"); !strings.Contains(body, "Всего на депозитах") {
		t.Error("депозиты не вернулись")
	}
}

func TestWorkoutsHTTP(t *testing.T) {
	ta := newTestApp(t)
	ta.Server.NowFunc = func() time.Time { return time.Date(2026, 11, 24, 8, 0, 0, 0, time.UTC) }
	a, _ := ta.signup(t, "Аня")
	b, _ := ta.signup(t, "Боря")
	if _, body := a.get("/workouts?month=2026-11"); !strings.Contains(body, "В этом месяце данных нет") {
		t.Fatal("пустой месяц тренировок")
	}
	code, body := a.post("/workouts", url.Values{"title": {"Грудь и спина"}, "duration": {"50"}})
	m := regexp.MustCompile(`"redirect":"/workouts/(\d+)"`).FindStringSubmatch(body)
	if code != 200 || m == nil {
		t.Fatalf("создание: %d %s", code, body)
	}
	wid := m[1]
	bench := idOf(t, ta, `SELECT e.id FROM exercises e JOIN users u ON u.id=e.user_id WHERE u.name='Аня' AND e.name='Жим лёжа'`)
	if code, body := a.post("/workouts/"+wid+"/sets", url.Values{"exercise": {bench}, "sets": {"3"}, "reps": {"10"}, "weight": {"60"}}); code != 200 || !strings.Contains(body, "3 подхода") {
		t.Fatalf("подходы: %s", body)
	}
	if code, body := a.post("/workouts/"+wid+"/sets", url.Values{"exercise": {"other"}, "exercise_new": {"Махи гирей"}, "sets": {"2"}, "reps": {"15"}, "weight": {"16"}}); code != 200 {
		t.Fatalf("новое упражнение: %s", body)
	}
	if code, body := a.post("/workouts/"+wid+"/sets", url.Values{"exercise": {bench}, "sets": {"0"}, "reps": {"10"}}); code != 422 || !strings.Contains(body, "Подходов") {
		t.Fatalf("0 подходов: %d %s", code, body)
	}
	if code, body := a.post("/workouts/"+wid+"/cardio", url.Values{"kind": {"Бег"}}); code != 422 || !strings.Contains(body, "время или дистанцию") {
		t.Fatalf("кардио без данных: %d %s", code, body)
	}
	a.post("/workouts/"+wid+"/cardio", url.Values{"kind": {"Бег"}, "duration": {"20"}, "distance": {"3,5"}})
	_, page := a.get("/workouts/" + wid)
	for _, s := range []string{"Грудь и спина", "Жим лёжа", "10 × 60 кг", "Махи гирей", "15 × 16 кг", "3,5 км"} {
		if !strings.Contains(page, s) {
			t.Errorf("на странице тренировки нет %q", s)
		}
	}
	_, list := a.get("/workouts?month=2026-11")
	if !strings.Contains(list, "Прогресс по упражнениям") || !strings.Contains(list, "2 280 кг") || !strings.Contains(list, "3,5 км") {
		t.Error("сводка месяца тренировок")
	}
	if _, ex := a.get("/exercises/" + bench); !strings.Contains(ex, "Лучший вес") || !strings.Contains(ex, "10 × 60 кг") {
		t.Error("прогресс упражнения")
	}
	// Тренировки видны на «Сегодня» и в «Итогах месяца».
	if _, today := a.get("/today"); !strings.Contains(today, "Тренировок") {
		t.Error("тренировки на «Сегодня»")
	}
	if _, month := a.get("/month?month=2026-11"); !strings.Contains(month, "Тренировка: Грудь и спина") {
		t.Error("тренировка в ленте месяца")
	}
	// Удаление подхода и отмена.
	set := idOf(t, ta, `SELECT id FROM workout_sets WHERE workout_id=? ORDER BY id LIMIT 1`, wid)
	if code, body := a.post("/workout-sets/"+set+"/delete", nil); code != 200 || !strings.Contains(body, "/workout-sets/"+set+"/restore") {
		t.Fatal("удаление подхода")
	}
	a.post("/workout-sets/"+set+"/restore", nil)
	// Б не видит и не трогает.
	for _, p := range []string{"/workouts/" + wid, "/workouts/" + wid + "/edit", "/exercises/" + bench, "/workouts/" + wid + "/sets/new"} {
		if code, _ := b.get(p); code != 404 {
			t.Errorf("Б открыл %s", p)
		}
	}
	if _, body := b.get("/workouts?month=2026-11"); strings.Contains(body, "Грудь и спина") {
		t.Error("Б видит тренировку А")
	}
	if code, _ := b.post("/workouts/"+wid+"/delete", nil); code != 404 {
		t.Error("Б удалил тренировку А")
	}
	if code, _ := b.post("/workout-sets/"+set+"/delete", nil); code != 404 {
		t.Error("Б удалил подход А")
	}
	// Удаление тренировки ведёт на список с «Отменить».
	if code, body := a.post("/workouts/"+wid+"/delete", nil); code != 200 || !strings.Contains(body, `"redirect":"/workouts"`) {
		t.Fatal("удаление тренировки")
	}
}
