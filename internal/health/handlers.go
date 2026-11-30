package health

import (
	"html/template"
	"strconv"
	"time"
	"unicode/utf8"

	"diary/internal/money"
	"diary/internal/ru"
	"diary/internal/web"
)

// Handlers — HTTP-обработчики здоровья.
type Handlers struct {
	Svc *Service
	Now func() time.Time
}

// Register подключает маршруты.
func Register(s *web.Server, svc *Service) *Handlers {
	h := &Handlers{Svc: svc, Now: s.Now}
	s.Handle("GET /health", h.page)
	s.Handle("GET /health/measure", h.measure)
	s.Handle("GET /health/food/new", h.foodForm)
	s.Handle("GET /health/food/{id}/edit", h.foodForm)
	s.Handle("POST /health/food", h.foodSave)
	s.Handle("POST /health/food/{id}", h.foodSave)
	s.Handle("POST /health/food/repeat-yesterday", h.repeatYesterday)
	s.Handle("GET /health/weight/new", func(c *web.Ctx) error { return c.Fragment("health/weightform", (*LogEntry)(nil)) })
	s.Handle("GET /health/weight/{id}/edit", h.logEdit("weight_logs", "health/weightform"))
	s.Handle("GET /health/steps/{id}/edit", h.logEdit("step_logs", "health/stepsform"))
	s.Handle("POST /health/weight", h.weightSave)
	s.Handle("GET /health/steps/new", func(c *web.Ctx) error { return c.Fragment("health/stepsform", (*LogEntry)(nil)) })
	s.Handle("POST /health/steps", h.stepsSave)
	s.Handle("POST /health/favorites/{id}/add", h.favoriteAdd)
	s.Handle("POST /health/profile", h.profileSave)
	for path, table := range map[string]string{"food": "food_entries", "favorites": "favorite_foods", "weight": "weight_logs", "steps": "step_logs"} {
		path, table := path, table
		s.Handle("POST /health/"+path+"/{id}/delete", func(c *web.Ctx) error {
			id, err := c.ID()
			if err != nil {
				return err
			}
			ok, err := h.Svc.Store.SoftDelete(c.Context(), table, c.UID(), id)
			if err != nil {
				return err
			}
			if !ok {
				return web.ErrNotFound
			}
			return c.Deleted("/health/" + path + "/" + strconv.FormatInt(id, 10) + "/restore")
		})
		s.Handle("POST /health/"+path+"/{id}/restore", func(c *web.Ctx) error {
			id, err := c.ID()
			if err != nil {
				return err
			}
			ok, err := h.Svc.Store.Restore(c.Context(), table, c.UID(), id)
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

// TodayFood — «Питание сегодня» (используется и на экране «Сегодня»).
type TodayFood struct {
	Items     []Food
	Kcal      int64
	Protein   int64
	Norm      int64
	Left      int64
	Pct       int64
	Favorites []Favorite
	HasYest   bool
}

// FoodToday собирает «Питание сегодня».
func (s *Service) FoodToday(c *web.Ctx, today time.Time) (TodayFood, error) {
	ctx, uid := c.Context(), c.UID()
	var v TodayFood
	var err error
	if v.Items, err = s.Store.FoodDay(ctx, uid, ymd(today)); err != nil {
		return v, err
	}
	for _, f := range v.Items {
		v.Kcal += f.Kcal
		v.Protein += f.ProteinG
	}
	if v.Norm, _, _, err = s.Norm(ctx, uid, today); err != nil {
		return v, err
	}
	if v.Norm > 0 {
		v.Left = v.Norm - v.Kcal
		if v.Left < 0 {
			v.Left = 0
		}
		v.Pct = v.Kcal * 100 / v.Norm
		if v.Pct > 100 {
			v.Pct = 100
		}
	}
	if v.Favorites, err = s.Store.Favorites(ctx, uid); err != nil {
		return v, err
	}
	y, err := s.Store.FoodDay(ctx, uid, ymd(today.AddDate(0, 0, -1)))
	v.HasYest = len(y) > 0
	return v, err
}

// PageView — экран «Здоровье».
type PageView struct {
	Steps        Week
	StepsAvg     int64
	StepsChart   template.HTML
	Kcal         Week
	Protein      Week
	KcalAvg      int64
	ProteinAvg   int64
	KcalChart    template.HTML
	ProteinChart template.HTML
	Weight       WeightSeries
	WeightChart  template.HTML
	Food         TodayFood
	Profile      Profile
	WeightNow    int64
	Activities   any
	Meals        any
}

// StepBars — столбики шагов за неделю (сегодня выделен).
func StepBars(w Week) []Bar {
	bars := make([]Bar, len(w.Days))
	for i, d := range w.Days {
		tip := ru.WeekdayShort(d) + ", " + ru.DateLong(d) + ": "
		if w.Has[i] {
			tip += ru.Int(w.Values[i]) + " " + ru.Plural(w.Values[i], "шаг", "шага", "шагов")
		} else {
			tip += "нет данных"
		}
		bars[i] = Bar{Label: ru.WeekdayShort(d), Tip: tip, Value: w.Values[i], Strong: i == len(w.Days)-1}
	}
	return bars
}

func foodBars(w Week, unit string) []Bar {
	bars := make([]Bar, len(w.Days))
	for i, d := range w.Days {
		tip := ru.WeekdayShort(d) + ", " + ru.DateLong(d) + ": "
		if w.Has[i] {
			tip += ru.Int(w.Values[i]) + " " + unit
		} else {
			tip += "нет записей"
		}
		last := i == len(w.Days)-1
		bars[i] = Bar{Label: ru.WeekdayShort(d), Tip: tip, Value: w.Values[i], Dashed: last}
		if last {
			bars[i].Tip += " (день ещё не закончился)"
		}
	}
	return bars
}

// WeightValues — значения для линии.
func (w WeightSeries) Values() []int64 {
	out := make([]int64, len(w.Points))
	for i, p := range w.Points {
		out[i] = p.Value
	}
	return out
}

func (h *Handlers) page(c *web.Ctx) error {
	ctx, uid := c.Context(), c.UID()
	today := h.today()
	var v PageView
	var err error
	if v.Steps, err = h.Svc.StepsWeek(ctx, uid, today); err != nil {
		return err
	}
	v.StepsAvg = v.Steps.Avg()
	v.StepsChart = BarChart(StepBars(v.Steps), 0, "Шаги за неделю")
	if v.Kcal, v.Protein, err = h.Svc.FoodWeek(ctx, uid, today); err != nil {
		return err
	}
	if v.Food, err = h.Svc.FoodToday(c, today); err != nil {
		return err
	}
	v.KcalAvg, v.ProteinAvg = v.Kcal.AvgExceptLast(), v.Protein.AvgExceptLast()
	v.KcalChart = BarChart(foodBars(v.Kcal, "ккал"), v.Food.Norm, "Калории за неделю; пунктир — ваш расход")
	v.ProteinChart = BarChart(foodBars(v.Protein, "г белка"), 0, "Белок за неделю")
	if v.Weight, err = h.Svc.Weight30(ctx, uid, today); err != nil {
		return err
	}
	v.WeightChart = LineChart(v.Weight.Values(), "Вес за 30 дней", false)
	if v.Profile, err = h.Svc.Store.Profile(ctx, uid); err != nil {
		return err
	}
	if v.WeightNow, err = h.Svc.Store.LastWeight(ctx, uid, ymd(today)); err != nil {
		return err
	}
	v.Activities = Activities
	return c.Page("health/page", web.View{Title: "Здоровье", Subtitle: "Шаги, питание, вес и профиль тела", Active: "health", Data: v})
}

func (h *Handlers) measure(c *web.Ctx) error { return c.Fragment("health/measure", nil) }

// FoodFormView — форма еды.
type FoodFormView struct {
	F     *Food
	Meals any
}

func (h *Handlers) foodForm(c *web.Ctx) error {
	v := FoodFormView{Meals: Meals}
	if c.R.PathValue("id") != "" {
		id, err := c.ID()
		if err != nil {
			return err
		}
		if v.F, err = h.Svc.Store.GetFood(c.Context(), c.UID(), id); err != nil {
			return err
		}
		if v.F == nil {
			return web.ErrNotFound
		}
	}
	return c.Fragment("health/foodform", v)
}

func validMeal(m string) bool { return MealName(m) != "" }

func (h *Handlers) foodSave(c *web.Ctx) error {
	ctx, uid := c.Context(), c.UID()
	var id int64
	if c.R.PathValue("id") != "" {
		var err error
		if id, err = c.ID(); err != nil {
			return err
		}
	}
	f := Food{Dish: c.Form("dish"), Meal: c.Form("meal")}
	if f.Dish == "" {
		return c.Invalid("Введите название блюда")
	}
	if utf8.RuneCountInString(f.Dish) > 200 {
		return c.Invalid("Слишком длинное название")
	}
	kcal, err := strconv.ParseInt(c.Form("kcal"), 10, 64)
	if err != nil || kcal < 0 || kcal > 20000 {
		return c.Invalid("Введите калории целым числом")
	}
	f.Kcal = kcal
	if p := c.Form("protein"); p != "" {
		if f.ProteinG, err = strconv.ParseInt(p, 10, 64); err != nil || f.ProteinG < 0 || f.ProteinG > 2000 {
			return c.Invalid("Введите белок в граммах целым числом")
		}
	}
	if !validMeal(f.Meal) {
		f.Meal = MealByHour(h.Now().Hour())
	}
	date, ok := c.FormDate("date", h.today())
	if !ok {
		return c.Invalid("Неверная дата")
	}
	f.EatenOn = ymd(date)
	if id == 0 {
		if _, err := h.Svc.Store.AddFood(ctx, uid, f); err != nil {
			return err
		}
	} else {
		found, err := h.Svc.Store.UpdateFood(ctx, uid, id, f)
		if err != nil {
			return err
		}
		if !found {
			return web.ErrNotFound
		}
	}
	if c.Form("favorite") != "" {
		if err := h.Svc.Store.AddFavorite(ctx, uid, f.Dish, f.Kcal, f.ProteinG); err != nil {
			return err
		}
	}
	return c.Saved()
}

func (h *Handlers) repeatYesterday(c *web.Ctx) error {
	today := h.today()
	n, err := h.Svc.Store.CopyDay(c.Context(), c.UID(), ymd(today.AddDate(0, 0, -1)), ymd(today))
	if err != nil {
		return err
	}
	if n == 0 {
		return c.Invalid("Вчера ничего не записано")
	}
	return c.Reply(web.Result{Toast: "Добавлено: " + ru.Int(n) + " " + ru.Plural(n, "запись", "записи", "записей")})
}

func (h *Handlers) favoriteAdd(c *web.Ctx) error {
	id, err := c.ID()
	if err != nil {
		return err
	}
	f, err := h.Svc.Store.Favorite(c.Context(), c.UID(), id)
	if err != nil {
		return err
	}
	if f == nil {
		return web.ErrNotFound
	}
	fid, err := h.Svc.Store.AddFood(c.Context(), c.UID(), Food{EatenOn: ymd(h.today()), Meal: MealByHour(h.Now().Hour()), Dish: f.Name, Kcal: f.Kcal, ProteinG: f.ProteinG})
	if err != nil {
		return err
	}
	return c.Reply(web.Result{Toast: "Добавлено: " + f.Name, Undo: "/health/food/" + strconv.FormatInt(fid, 10) + "/delete"})
}

// ParseKg — «76,4» → 76400 граммов.
func ParseKg(s string) (int64, bool) {
	v, err := money.Parse(s) // сотые доли кг
	if err != nil || v <= 0 || v > 50000 {
		return 0, false
	}
	return v * 10, true
}

func (h *Handlers) weightSave(c *web.Ctx) error {
	g, ok := ParseKg(c.Form("kg"))
	if !ok {
		return c.Invalid("Введите вес в килограммах, например 76,4")
	}
	date, okDate := c.FormDate("date", h.today())
	if !okDate {
		return c.Invalid("Неверная дата")
	}
	if err := h.Svc.Store.SetWeight(c.Context(), c.UID(), ymd(date), g); err != nil {
		return err
	}
	if err := h.dropMoved(c, "weight_logs", ymd(date)); err != nil {
		return err
	}
	return c.Saved()
}

func (h *Handlers) stepsSave(c *web.Ctx) error {
	n, err := strconv.ParseInt(stripSpaces(c.Form("steps")), 10, 64)
	if err != nil || n < 0 || n > 200000 {
		return c.Invalid("Введите число шагов")
	}
	date, okDate := c.FormDate("date", h.today())
	if !okDate {
		return c.Invalid("Неверная дата")
	}
	if err := h.Svc.Store.SetSteps(c.Context(), c.UID(), ymd(date), n); err != nil {
		return err
	}
	if err := h.dropMoved(c, "step_logs", ymd(date)); err != nil {
		return err
	}
	return c.Saved()
}

func stripSpaces(s string) string {
	out := make([]rune, 0, len(s))
	for _, r := range s {
		if r != ' ' && r != ' ' && r != ' ' {
			out = append(out, r)
		}
	}
	return string(out)
}

func (h *Handlers) profileSave(c *web.Ctx) error {
	p := Profile{Sex: c.Form("sex")}
	var err error
	if p.HeightCM, err = strconv.ParseInt(c.Form("height"), 10, 64); err != nil || p.HeightCM < 50 || p.HeightCM > 260 {
		return c.Invalid("Введите рост в сантиметрах")
	}
	if p.Activity = c.FormInt("activity"); p.Activity == 0 {
		return c.Invalid("Выберите уровень активности")
	}
	validAct := false
	for _, a := range Activities {
		if a.Value == p.Activity {
			validAct = true
		}
	}
	if !validAct {
		return c.Invalid("Выберите уровень активности")
	}
	if f := c.Form("fat"); f != "" {
		v, err := money.Parse(f) // сотые доли процента
		if err != nil || v <= 0 || v >= 7000 {
			return c.Invalid("Введите процент жира, например 18")
		}
		p.FatTenths = v / 10
	}
	if y := c.Form("birth_year"); y != "" {
		if p.BirthYear, err = strconv.ParseInt(y, 10, 64); err != nil || p.BirthYear < 1900 || p.BirthYear > int64(h.Now().Year()) {
			return c.Invalid("Неверный год рождения")
		}
	}
	if p.Sex != "" && p.Sex != "m" && p.Sex != "f" {
		return c.Invalid("Неверный пол")
	}
	if p.FatTenths == 0 && (p.BirthYear == 0 || p.Sex == "") {
		return c.Invalid("Для расчёта нормы укажите процент жира или пол и год рождения")
	}
	if err := h.Svc.Store.SaveProfile(c.Context(), c.UID(), p); err != nil {
		return err
	}
	return c.Saved()
}

// logEdit открывает ту же форму веса или шагов с данными записи.
func (h *Handlers) logEdit(table, tmpl string) web.HandlerFunc {
	return func(c *web.Ctx) error {
		id, err := c.ID()
		if err != nil {
			return err
		}
		e, err := h.Svc.Store.LogGet(c.Context(), c.UID(), table, id)
		if err != nil {
			return err
		}
		if e == nil {
			return web.ErrNotFound
		}
		return c.Fragment(tmpl, e)
	}
}

// dropMoved — при правке записи с переносом на другую дату старая запись удаляется.
func (h *Handlers) dropMoved(c *web.Ctx, table, newDay string) error {
	id := c.FormInt("id")
	if id == 0 {
		return nil
	}
	old, err := h.Svc.Store.LogGet(c.Context(), c.UID(), table, id)
	if err != nil || old == nil || old.Day == newDay {
		return err
	}
	_, err = h.Svc.Store.SoftDelete(c.Context(), table, c.UID(), id)
	return err
}

// KgInput — «76,4» для поля ввода.
func (e LogEntry) KgInput() string {
	t := (e.Value + 50) / 100
	if t%10 == 0 {
		return strconv.FormatInt(t/10, 10)
	}
	return strconv.FormatInt(t/10, 10) + "," + strconv.FormatInt(t%10, 10)
}
