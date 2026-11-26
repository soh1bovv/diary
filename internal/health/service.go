package health

import (
	"context"
	"math"
	"time"

	"diary/internal/ru"
)

// Приёмы пищи.
var Meals = []struct{ Key, Name string }{{"breakfast", "Завтрак"}, {"lunch", "Обед"}, {"dinner", "Ужин"}, {"snack", "Перекус"}}

// MealName — «Завтрак».
func MealName(key string) string {
	for _, m := range Meals {
		if m.Key == key {
			return m.Name
		}
	}
	return ""
}

// MealByHour — приём пищи по времени суток для быстрого добавления из избранного.
func MealByHour(h int) string {
	switch {
	case h >= 5 && h < 11:
		return "breakfast"
	case h >= 11 && h < 16:
		return "lunch"
	case h >= 16 && h < 21:
		return "dinner"
	default:
		return "snack"
	}
}

// Activities — уровни активности (коэффициент × 1000).
var Activities = []struct {
	Value int64
	Name  string
}{{1200, "Почти без движения"}, {1375, "Лёгкая: 1–3 тренировки или прогулки в неделю"}, {1550, "Средняя: 3–5 раз в неделю"}, {1725, "Высокая: 6–7 раз в неделю"}, {1900, "Очень высокая: физическая работа"}}

// DailyNorm — суточный расход энергии (норма), ккал; 0, если данных не хватает.
//
// Если указан процент жира — формула Кэтча–МакАрдла: 370 + 21,6 × безжировая масса (кг).
// Иначе — Миффлина–Сан Жеора: 10 × вес + 6,25 × рост − 5 × возраст + 5 (муж.) / −161 (жен.).
// Результат умножается на коэффициент активности.
// Пример из макета: 76,4 кг, жир 18 %, активность 1,55 → 2 671 ккал.
func DailyNorm(p Profile, weightGrams int64, year int) int64 {
	if !p.Exists || weightGrams <= 0 || p.Activity <= 0 {
		return 0
	}
	w := float64(weightGrams) / 1000
	var bmr float64
	switch {
	case p.FatTenths > 0:
		lbm := w * (1 - float64(p.FatTenths)/1000)
		bmr = 370 + 21.6*lbm
	case p.HeightCM > 0 && p.BirthYear > 0 && p.Sex != "":
		age := float64(year) - float64(p.BirthYear)
		bmr = 10*w + 6.25*float64(p.HeightCM) - 5*age
		if p.Sex == "m" {
			bmr += 5
		} else {
			bmr -= 161
		}
	default:
		return 0
	}
	return int64(math.Round(bmr * float64(p.Activity) / 1000))
}

// Service — логика здоровья.
type Service struct {
	Store *Store
	Loc   *time.Location
}

// Week — значения за 7 дней, заканчивая today.
type Week struct {
	Days   []time.Time
	Values []int64
	Has    []bool
}

func lastDays(today time.Time, n int) []time.Time {
	out := make([]time.Time, n)
	for i := 0; i < n; i++ {
		out[i] = today.AddDate(0, 0, i-n+1)
	}
	return out
}

func ymd(t time.Time) string { return t.Format("2006-01-02") }

// StepsWeek — шаги за неделю.
func (s *Service) StepsWeek(ctx context.Context, uid int64, today time.Time) (Week, error) {
	days := lastDays(today, 7)
	vals, err := s.Store.Steps(ctx, uid, ymd(days[0]), ymd(today.AddDate(0, 0, 1)))
	if err != nil {
		return Week{}, err
	}
	return fill(days, vals), nil
}

func fill(days []time.Time, vals []DayValue) Week {
	m := map[string]int64{}
	for _, v := range vals {
		m[v.Day] = v.Value
	}
	w := Week{Days: days, Values: make([]int64, len(days)), Has: make([]bool, len(days))}
	for i, d := range days {
		w.Values[i], w.Has[i] = m[ymd(d)]
	}
	return w
}

// Avg — среднее по дням с данными (0, если данных нет).
func (w Week) Avg() int64 {
	var sum, n int64
	for i, v := range w.Values {
		if w.Has[i] {
			sum += v
			n++
		}
	}
	if n == 0 {
		return 0
	}
	return int64(math.Round(float64(sum) / float64(n)))
}

// AvgExceptLast — среднее по дням с данными без последнего (сегодняшнего, ещё не законченного) дня.
// Если других дней нет, считается и сегодняшний.
func (w Week) AvgExceptLast() int64 {
	if len(w.Values) == 0 {
		return 0
	}
	cut := Week{Values: w.Values[:len(w.Values)-1], Has: w.Has[:len(w.Has)-1]}
	if cut.Avg() == 0 && !anyTrue(cut.Has) {
		return w.Avg()
	}
	return cut.Avg()
}

func anyTrue(b []bool) bool {
	for _, x := range b {
		if x {
			return true
		}
	}
	return false
}

// Last — значение за последний день.
func (w Week) Last() int64 {
	if len(w.Values) == 0 {
		return 0
	}
	return w.Values[len(w.Values)-1]
}

// Empty — нет ни одного значения.
func (w Week) Empty() bool { return !anyTrue(w.Has) }

// FoodWeek — ккал и белок за неделю.
func (s *Service) FoodWeek(ctx context.Context, uid int64, today time.Time) (kcal, protein Week, err error) {
	days := lastDays(today, 7)
	totals, err := s.Store.FoodTotals(ctx, uid, ymd(days[0]), ymd(today.AddDate(0, 0, 1)))
	if err != nil {
		return
	}
	var kv, pv []DayValue
	for d, t := range totals {
		kv = append(kv, DayValue{d, t[0]})
		pv = append(pv, DayValue{d, t[1]})
	}
	return fill(days, kv), fill(days, pv), nil
}

// WeightSeries — вес за последние 30 дней.
type WeightSeries struct {
	Points []DayValue // граммы
}

// First, Last, Delta — первое и последнее значение и разница (граммы).
func (w WeightSeries) First() int64 {
	if len(w.Points) == 0 {
		return 0
	}
	return w.Points[0].Value
}

// Last — последнее значение.
func (w WeightSeries) Last() int64 {
	if len(w.Points) == 0 {
		return 0
	}
	return w.Points[len(w.Points)-1].Value
}

// Delta — изменение за период.
func (w WeightSeries) Delta() int64 { return w.Last() - w.First() }

// Weight30 — вес за 30 дней до today включительно.
func (s *Service) Weight30(ctx context.Context, uid int64, today time.Time) (WeightSeries, error) {
	pts, err := s.Store.Weights(ctx, uid, ymd(today.AddDate(0, 0, -29)), ymd(today.AddDate(0, 0, 1)))
	return WeightSeries{Points: pts}, err
}

// WeightBetween — вес за произвольный период [from, to).
func (s *Service) WeightBetween(ctx context.Context, uid int64, from, to time.Time) (WeightSeries, error) {
	pts, err := s.Store.Weights(ctx, uid, ymd(from), ymd(to))
	return WeightSeries{Points: pts}, err
}

// Norm — норма пользователя на дату.
func (s *Service) Norm(ctx context.Context, uid int64, day time.Time) (int64, Profile, int64, error) {
	p, err := s.Store.Profile(ctx, uid)
	if err != nil {
		return 0, p, 0, err
	}
	w, err := s.Store.LastWeight(ctx, uid, ymd(day))
	if err != nil {
		return 0, p, 0, err
	}
	return DailyNorm(p, w, day.Year()), p, w, nil
}

// AvgDeficit — средний дефицит калорий: норма минус съеденное, в среднем по дням с записями о еде
// в периоде [from, to). Положительное — едите меньше, чем тратите. ok=false, если нет нормы или записей.
func AvgDeficit(norm int64, eaten map[string][2]int64, from, to time.Time) (int64, bool) {
	if norm <= 0 {
		return 0, false
	}
	var sum, n int64
	for d := from; d.Before(to); d = d.AddDate(0, 0, 1) {
		if t, ok := eaten[ymd(d)]; ok {
			sum += norm - t[0]
			n++
		}
	}
	if n == 0 {
		return 0, false
	}
	return int64(math.Round(float64(sum) / float64(n))), true
}

// Deficit — средний дефицит за период [from, to) (сегодняшний день не учитывается, если он внутри).
func (s *Service) Deficit(ctx context.Context, uid int64, from, to, today time.Time) (int64, bool, error) {
	if !to.Before(today.AddDate(0, 0, 1)) {
		to = today
	}
	if !from.Before(to) {
		return 0, false, nil
	}
	norm, _, _, err := s.Norm(ctx, uid, to.AddDate(0, 0, -1))
	if err != nil {
		return 0, false, err
	}
	eaten, err := s.Store.FoodTotals(ctx, uid, ymd(from), ymd(to))
	if err != nil {
		return 0, false, err
	}
	v, ok := AvgDeficit(norm, eaten, from, to)
	return v, ok, nil
}

// DeficitText — «Едите меньше, чем тратите — на 331 ккал в день» / «Едите больше, чем тратите — на 120 ккал в день».
func DeficitText(v int64) string {
	if v >= 0 {
		return "Едите меньше, чем тратите — на " + ru.Int(v) + " ккал в день"
	}
	return "Едите больше, чем тратите — на " + ru.Int(-v) + " ккал в день"
}
