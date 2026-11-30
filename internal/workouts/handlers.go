package workouts

import (
	"html/template"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"diary/internal/health"
	"diary/internal/ru"
	"diary/internal/web"
)

// Handlers — HTTP-обработчики тренировок.
type Handlers struct {
	Store *Store
	Loc   *time.Location
	Now   func() time.Time
}

// Register подключает маршруты.
func Register(s *web.Server, st *Store) *Handlers {
	h := &Handlers{Store: st, Loc: s.Loc, Now: s.Now}
	s.Handle("GET /workouts", h.list)
	s.Handle("GET /workouts/new", h.form)
	s.Handle("POST /workouts", h.save)
	s.Handle("GET /workouts/{id}", h.page)
	s.Handle("GET /workouts/{id}/edit", h.form)
	s.Handle("POST /workouts/{id}", h.save)
	s.Handle("GET /workouts/{id}/sets/new", h.setsForm)
	s.Handle("POST /workouts/{id}/sets", h.setsSave)
	s.Handle("GET /workouts/{id}/cardio/new", h.cardioForm)
	s.Handle("POST /workouts/{id}/cardio", h.cardioSave)
	s.Handle("GET /exercises/{id}", h.exercise)
	s.Handle("GET /workout-sets/{id}/edit", h.setEdit)
	s.Handle("POST /workout-sets/{id}", h.setUpdate)
	s.Handle("POST /workouts/{id}/repeat", h.repeat)
	s.Handle("POST /workouts/repeat-last", h.repeat)
	for path, table := range map[string]string{"workouts": "workouts", "workout-sets": "workout_sets", "workout-cardio": "workout_cardio"} {
		path, table := path, table
		s.Handle("POST /"+path+"/{id}/delete", func(c *web.Ctx) error {
			id, err := c.ID()
			if err != nil {
				return err
			}
			ok, err := h.Store.SoftDelete(c.Context(), table, c.UID(), id)
			if err != nil {
				return err
			}
			if !ok {
				return web.ErrNotFound
			}
			undo := "/" + path + "/" + strconv.FormatInt(id, 10) + "/restore"
			if table == "workouts" {
				return c.Reply(web.Result{Toast: "Запись удалена", Undo: undo, Redirect: "/workouts"})
			}
			return c.Deleted(undo)
		})
		s.Handle("POST /"+path+"/{id}/restore", func(c *web.Ctx) error {
			id, err := c.ID()
			if err != nil {
				return err
			}
			ok, err := h.Store.Restore(c.Context(), table, c.UID(), id)
			if err != nil {
				return err
			}
			if !ok {
				return web.ErrNotFound
			}
			return c.Reply(web.Result{Toast: "Запись восстановлена"})
		})
	}
	return h
}

func (h *Handlers) today() time.Time { return web.DayOf(h.Now()) }

func monthBounds(m time.Time) (string, string) {
	first := time.Date(m.Year(), m.Month(), 1, 0, 0, 0, 0, m.Location())
	return first.Format("2006-01-02"), first.AddDate(0, 1, 0).Format("2006-01-02")
}

// ListView — экран «Тренировки».
type ListView struct {
	Month     time.Time
	Nav       web.MonthNav
	Workouts  []*Workout
	Stats     MonthStats
	Exercises []ExerciseSummary
	Loc       *time.Location
}

// Date — дата тренировки.
func (w *Workout) Date(loc *time.Location) time.Time {
	t, _ := time.ParseInLocation("2006-01-02", w.DoneOn, loc)
	return t
}

func (h *Handlers) list(c *web.Ctx) error {
	ctx, uid := c.Context(), c.UID()
	m := c.Month()
	from, to := monthBounds(m)
	v := ListView{Month: m, Nav: web.NewMonthNav("/workouts", m, c.R.URL.Query()), Loc: h.Loc}
	var err error
	if v.Workouts, err = h.Store.List(ctx, uid, from, to); err != nil {
		return err
	}
	v.Stats = Stats(v.Workouts)
	all, err := h.Store.AllSets(ctx, uid)
	if err != nil {
		return err
	}
	v.Exercises = Summaries(all)
	return c.Page("workouts/list", web.View{Title: "Тренировки", Subtitle: "Силовые и кардио, прогресс по упражнениям", Active: "workouts", Data: v})
}

func (h *Handlers) get(c *web.Ctx) (*Workout, error) {
	id, err := c.ID()
	if err != nil {
		return nil, err
	}
	w, err := h.Store.Get(c.Context(), c.UID(), id)
	if err != nil {
		return nil, err
	}
	if w == nil {
		return nil, web.ErrNotFound
	}
	return w, nil
}

// PageView — страница тренировки.
type PageView struct {
	W   *Workout
	Loc *time.Location
}

func (h *Handlers) page(c *web.Ctx) error {
	w, err := h.get(c)
	if err != nil {
		return err
	}
	back := "/workouts?month=" + w.DoneOn[:7]
	return c.Page("workouts/page", web.View{Title: w.Name(), Active: "workouts",
		Back:   &web.Link{Title: "Назад", URL: back},
		Crumbs: []web.Link{{Title: "Тренировки", URL: back}, {Title: ru.DateLong(w.Date(h.Loc))}}, Data: PageView{W: w, Loc: h.Loc}})
}

func (h *Handlers) form(c *web.Ctx) error {
	var w *Workout
	if c.R.PathValue("id") != "" {
		var err error
		if w, err = h.get(c); err != nil {
			return err
		}
	}
	return c.Fragment("workouts/form", w)
}

func (h *Handlers) save(c *web.Ctx) error {
	var id int64
	if c.R.PathValue("id") != "" {
		var err error
		if id, err = c.ID(); err != nil {
			return err
		}
	}
	w := Workout{Title: c.Form("title"), Note: c.Form("note")}
	if utf8.RuneCountInString(w.Title) > 100 || utf8.RuneCountInString(w.Note) > 2000 {
		return c.Invalid("Слишком длинный текст")
	}
	if d := c.Form("duration"); d != "" {
		n, err := strconv.ParseInt(d, 10, 64)
		if err != nil || n < 0 || n > 24*60 {
			return c.Invalid("Длительность — число минут")
		}
		w.DurationMin = n
	}
	date, ok := c.FormDate("date", h.today())
	if !ok {
		return c.Invalid("Неверная дата")
	}
	w.DoneOn = date.Format("2006-01-02")
	nid, found, err := h.Store.Save(c.Context(), c.UID(), id, w)
	if err != nil {
		return err
	}
	if !found {
		return web.ErrNotFound
	}
	if id == 0 {
		// Новая тренировка — сразу на её страницу, чтобы добавить упражнения.
		return c.Reply(web.Result{Toast: "Тренировка создана", Redirect: "/workouts/" + strconv.FormatInt(nid, 10)})
	}
	return c.Saved()
}

// SetsFormView — форма «Добавить упражнение».
type SetsFormView struct {
	W         *Workout
	Exercises []Exercise
	Preset    int64
}

func (h *Handlers) setsForm(c *web.Ctx) error {
	w, err := h.get(c)
	if err != nil {
		return err
	}
	ex, err := h.Store.Exercises(c.Context(), c.UID())
	if err != nil {
		return err
	}
	return c.Fragment("workouts/setsform", SetsFormView{W: w, Exercises: ex, Preset: c.QueryInt("exercise")})
}

func (h *Handlers) setsSave(c *web.Ctx) error {
	ctx, uid := c.Context(), c.UID()
	w, err := h.get(c)
	if err != nil {
		return err
	}
	exID := c.FormInt("exercise")
	if name := c.Form("exercise_new"); name != "" {
		if utf8.RuneCountInString(name) > 60 {
			return c.Invalid("Слишком длинное название упражнения")
		}
		if exID, err = h.Store.EnsureExercise(ctx, uid, name); err != nil {
			return err
		}
	}
	if exID == 0 {
		return c.Invalid("Выберите упражнение или введите новое")
	}
	sets, err := strconv.ParseInt(c.Form("sets"), 10, 64)
	if err != nil || sets < 1 || sets > 20 {
		return c.Invalid("Подходов — от 1 до 20")
	}
	reps, err := strconv.ParseInt(c.Form("reps"), 10, 64)
	if err != nil || reps < 1 || reps > 1000 {
		return c.Invalid("Повторов — целое число больше нуля")
	}
	weight, ok := ParseKg(c.Form("weight"))
	if !ok {
		return c.Invalid("Вес в килограммах, например 62,5; пусто — свой вес")
	}
	n, err := h.Store.AddSets(ctx, uid, w.ID, exID, sets, reps, weight)
	if err != nil {
		return err
	}
	if n == 0 {
		return web.ErrNotFound
	}
	return c.Reply(web.Result{Toast: "Добавлено: " + ru.Int(n) + " " + ru.Plural(n, "подход", "подхода", "подходов")})
}

func (h *Handlers) cardioForm(c *web.Ctx) error {
	w, err := h.get(c)
	if err != nil {
		return err
	}
	return c.Fragment("workouts/cardioform", map[string]any{"W": w, "Kinds": CardioKinds})
}

func (h *Handlers) cardioSave(c *web.Ctx) error {
	w, err := h.get(c)
	if err != nil {
		return err
	}
	cd := Cardio{Kind: c.Form("kind")}
	if cd.Kind == "other" || cd.Kind == "" {
		cd.Kind = c.Form("kind_other")
	}
	cd.Kind = strings.TrimSpace(cd.Kind)
	if cd.Kind == "" {
		return c.Invalid("Выберите вид кардио")
	}
	if utf8.RuneCountInString(cd.Kind) > 40 {
		return c.Invalid("Слишком длинное название")
	}
	if d := c.Form("duration"); d != "" {
		if cd.DurationMin, err = strconv.ParseInt(d, 10, 64); err != nil || cd.DurationMin < 0 || cd.DurationMin > 24*60 {
			return c.Invalid("Время — число минут")
		}
	}
	var ok bool
	if cd.DistanceM, ok = ParseKm(c.Form("distance")); !ok {
		return c.Invalid("Дистанция в километрах, например 5,2")
	}
	if k := c.Form("kcal"); k != "" {
		if cd.Kcal, err = strconv.ParseInt(k, 10, 64); err != nil || cd.Kcal < 0 || cd.Kcal > 20000 {
			return c.Invalid("Калории — целое число")
		}
	}
	if cd.DurationMin == 0 && cd.DistanceM == 0 {
		return c.Invalid("Укажите время или дистанцию")
	}
	id, err := h.Store.AddCardio(c.Context(), c.UID(), w.ID, cd)
	if err != nil {
		return err
	}
	if id == 0 {
		return web.ErrNotFound
	}
	return c.Saved()
}

// ExerciseView — прогресс упражнения.
type ExerciseView struct {
	E        *Exercise
	Progress []Progress
	Chart    template.HTML
	MaxG     int64
	Loc      *time.Location
}

func (h *Handlers) exercise(c *web.Ctx) error {
	id, err := c.ID()
	if err != nil {
		return err
	}
	e, err := h.Store.Exercise(c.Context(), c.UID(), id)
	if err != nil {
		return err
	}
	if e == nil {
		return web.ErrNotFound
	}
	sets, err := h.Store.ExerciseSets(c.Context(), c.UID(), id)
	if err != nil {
		return err
	}
	v := ExerciseView{E: e, Progress: ExerciseProgress(sets), Loc: h.Loc}
	var vals []int64
	for _, p := range v.Progress {
		vals = append(vals, p.Best.WeightG)
		if p.Best.WeightG > v.MaxG {
			v.MaxG = p.Best.WeightG
		}
	}
	if len(vals) > 0 && v.MaxG > 0 {
		v.Chart = health.LineChart(vals, "Лучший вес по тренировкам: "+e.Name, true)
	}
	// Для таблицы — новые сверху.
	for i, j := 0, len(v.Progress)-1; i < j; i, j = i+1, j-1 {
		v.Progress[i], v.Progress[j] = v.Progress[j], v.Progress[i]
	}
	return c.Page("workouts/exercise", web.View{Title: e.Name, Active: "workouts",
		Back:   &web.Link{Title: "Назад", URL: "/workouts"},
		Crumbs: []web.Link{{Title: "Тренировки", URL: "/workouts"}, {Title: e.Name}}, Data: v})
}

// Day — дата прогресса.
func (p Progress) Date(loc *time.Location) time.Time {
	t, _ := time.ParseInLocation("2006-01-02", p.Day, loc)
	return t
}

func (h *Handlers) setEdit(c *web.Ctx) error {
	id, err := c.ID()
	if err != nil {
		return err
	}
	st, err := h.Store.GetSet(c.Context(), c.UID(), id)
	if err != nil {
		return err
	}
	if st == nil {
		return web.ErrNotFound
	}
	return c.Fragment("workouts/setform", st)
}

func (h *Handlers) setUpdate(c *web.Ctx) error {
	id, err := c.ID()
	if err != nil {
		return err
	}
	reps, err := strconv.ParseInt(c.Form("reps"), 10, 64)
	if err != nil || reps < 1 || reps > 1000 {
		return c.Invalid("Повторов — целое число больше нуля")
	}
	weight, ok := ParseKg(c.Form("weight"))
	if !ok {
		return c.Invalid("Вес в килограммах, например 62,5; пусто — свой вес")
	}
	found, err := h.Store.UpdateSet(c.Context(), c.UID(), id, reps, weight)
	if err != nil {
		return err
	}
	if !found {
		return web.ErrNotFound
	}
	return c.Saved()
}

// repeat повторяет тренировку (или последнюю, если id не задан) на сегодня и открывает новую.
func (h *Handlers) repeat(c *web.Ctx) error {
	ctx, uid := c.Context(), c.UID()
	var id int64
	if c.R.PathValue("id") != "" {
		var err error
		if id, err = c.ID(); err != nil {
			return err
		}
	} else {
		var err error
		if id, err = h.Store.LastID(ctx, uid); err != nil {
			return err
		}
		if id == 0 {
			return c.Invalid("Тренировок ещё нет")
		}
	}
	nid, err := h.Store.Copy(ctx, uid, id, h.today().Format("2006-01-02"))
	if err != nil {
		return err
	}
	if nid == 0 {
		return web.ErrNotFound
	}
	return c.Reply(web.Result{Toast: "Тренировка повторена на сегодня — поправьте веса и повторы, если нужно", Redirect: "/workouts/" + strconv.FormatInt(nid, 10)})
}

// WeightInput — «62,5» для поля ввода (пусто — свой вес).
func (s Set) WeightInput() string {
	if s.WeightG == 0 {
		return ""
	}
	return strings.Replace(KgText(s.WeightG), "\u00a0", "", -1)
}
