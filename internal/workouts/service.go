package workouts

import (
	"sort"
	"strconv"
	"strings"

	"diary/internal/money"
	"diary/internal/ru"
)

// CardioKinds — виды кардио для быстрого выбора; можно ввести и свой.
var CardioKinds = []string{"Бег", "Ходьба", "Велосипед", "Плавание", "Скакалка"}

// Volume — тоннаж подхода в граммах: повторы × вес.
func (s Set) Volume() int64 { return s.Reps * s.WeightG }

// Label — «10 × 60 кг» или «12 × свой вес».
func (s Set) Label() string {
	if s.WeightG == 0 {
		return ru.Int(s.Reps) + " × свой вес"
	}
	return ru.Int(s.Reps) + " × " + KgText(s.WeightG) + " кг"
}

// KgText — «62,5» или «60» из граммов (до десятых, без «,0»).
func KgText(g int64) string {
	t := (g + 50) / 100 // десятые кг
	if t%10 == 0 {
		return ru.Int(t / 10)
	}
	return ru.Dec1(t)
}

// KmText — «5,2» из метров (до десятых).
func KmText(m int64) string { return ru.Dec1((m + 50) / 100) }

// DurationText — «45 мин», «1 ч 30 мин».
func DurationText(min int64) string {
	switch {
	case min <= 0:
		return ""
	case min < 60:
		return strconv.FormatInt(min, 10) + " мин"
	case min%60 == 0:
		return strconv.FormatInt(min/60, 10) + " ч"
	default:
		return strconv.FormatInt(min/60, 10) + " ч " + strconv.FormatInt(min%60, 10) + " мин"
	}
}

// Group — подходы одного упражнения внутри тренировки.
type Group struct {
	ExerciseID int64
	Name       string
	Sets       []Set
}

// Groups — подходы, сгруппированные по упражнениям в порядке первого подхода.
func (w *Workout) Groups() []Group {
	var out []Group
	idx := map[int64]int{}
	for _, s := range w.Sets {
		i, ok := idx[s.ExerciseID]
		if !ok {
			i = len(out)
			idx[s.ExerciseID] = i
			out = append(out, Group{ExerciseID: s.ExerciseID, Name: s.Exercise})
		}
		out[i].Sets = append(out[i].Sets, s)
	}
	return out
}

// Volume — тоннаж тренировки в граммах.
func (w *Workout) Volume() int64 {
	var v int64
	for _, s := range w.Sets {
		v += s.Volume()
	}
	return v
}

// DistanceM — дистанция кардио в метрах.
func (w *Workout) DistanceM() int64 {
	var d int64
	for _, c := range w.Cardio {
		d += c.DistanceM
	}
	return d
}

// Minutes — длительность: указанная у тренировки, иначе сумма кардио.
func (w *Workout) Minutes() int64 {
	if w.DurationMin > 0 {
		return w.DurationMin
	}
	var m int64
	for _, c := range w.Cardio {
		m += c.DurationMin
	}
	return m
}

// Name — название: заданное, иначе упражнения и виды кардио через запятую.
func (w *Workout) Name() string {
	if strings.TrimSpace(w.Title) != "" {
		return w.Title
	}
	var parts []string
	for _, g := range w.Groups() {
		parts = append(parts, g.Name)
	}
	for _, c := range w.Cardio {
		parts = append(parts, c.Kind)
	}
	if len(parts) == 0 {
		return "Тренировка"
	}
	if len(parts) > 3 {
		parts = append(parts[:3], "…")
	}
	return strings.Join(parts, ", ")
}

// Summary — «45 мин · 3 упражнения · 12 подходов · бег 5,2 км».
func (w *Workout) Summary() string {
	var parts []string
	if d := DurationText(w.Minutes()); d != "" {
		parts = append(parts, d)
	}
	if g := int64(len(w.Groups())); g > 0 {
		parts = append(parts, ru.Int(g)+" "+ru.Plural(g, "упражнение", "упражнения", "упражнений"))
		n := int64(len(w.Sets))
		parts = append(parts, ru.Int(n)+" "+ru.Plural(n, "подход", "подхода", "подходов"))
	}
	for _, c := range w.Cardio {
		s := strings.ToLower(c.Kind)
		if c.DistanceM > 0 {
			s += " " + KmText(c.DistanceM) + " км"
		} else if c.DurationMin > 0 {
			s += " " + DurationText(c.DurationMin)
		}
		parts = append(parts, s)
	}
	if len(parts) == 0 {
		return "Пока ничего не записано"
	}
	return strings.Join(parts, " · ")
}

// MonthStats — сводка тренировок за период.
type MonthStats struct {
	Count     int64
	Minutes   int64
	VolumeG   int64
	DistanceM int64
	Days      int64 // дней с тренировками
}

// Stats считает сводку.
func Stats(ws []*Workout) MonthStats {
	var st MonthStats
	days := map[string]bool{}
	for _, w := range ws {
		st.Count++
		st.Minutes += w.Minutes()
		st.VolumeG += w.Volume()
		st.DistanceM += w.DistanceM()
		days[w.DoneOn] = true
	}
	st.Days = int64(len(days))
	return st
}

// VolumeText — «12 450 кг» (целые килограммы).
func VolumeText(g int64) string { return ru.Int((g+500)/1000) + " кг" }

// Progress — лучшие результаты упражнения по дням.
type Progress struct {
	Day     string
	Best    Set   // подход с наибольшим весом (при равенстве — больше повторов)
	Sets    int64 // подходов за день
	VolumeG int64
}

// ExerciseProgress сворачивает подходы упражнения по дням (старые сверху).
func ExerciseProgress(sets []Set) []Progress {
	var out []Progress
	idx := map[string]int{}
	for _, s := range sets {
		i, ok := idx[s.DoneOn]
		if !ok {
			i = len(out)
			idx[s.DoneOn] = i
			out = append(out, Progress{Day: s.DoneOn, Best: s})
		}
		p := &out[i]
		p.Sets++
		p.VolumeG += s.Volume()
		if s.WeightG > p.Best.WeightG || (s.WeightG == p.Best.WeightG && s.Reps > p.Best.Reps) {
			p.Best = s
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Day < out[j].Day })
	return out
}

// ExerciseSummary — строка списка «Прогресс по упражнениям».
type ExerciseSummary struct {
	ID       int64
	Name     string
	Last     Progress
	MaxG     int64
	Sessions int
}

// Summaries — упражнения, которые выполнялись, с последним результатом и рекордом; недавние сверху.
func Summaries(sets []Set) []ExerciseSummary {
	by := map[int64][]Set{}
	names := map[int64]string{}
	for _, s := range sets {
		by[s.ExerciseID] = append(by[s.ExerciseID], s)
		names[s.ExerciseID] = s.Exercise
	}
	var out []ExerciseSummary
	for id, ss := range by {
		p := ExerciseProgress(ss)
		e := ExerciseSummary{ID: id, Name: names[id], Last: p[len(p)-1], Sessions: len(p)}
		for _, x := range ss {
			if x.WeightG > e.MaxG {
				e.MaxG = x.WeightG
			}
		}
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Last.Day != out[j].Last.Day {
			return out[i].Last.Day > out[j].Last.Day
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// ParseKg — «62,5» → 62 500 граммов; пусто — 0 (свой вес).
func ParseKg(s string) (int64, bool) {
	if strings.TrimSpace(s) == "" {
		return 0, true
	}
	v, err := money.Parse(s) // сотые кг
	if err != nil || v > 100000 {
		return 0, false
	}
	return v * 10, true
}

// ParseKm — «5,2» → 5 200 метров; пусто — 0.
func ParseKm(s string) (int64, bool) {
	if strings.TrimSpace(s) == "" {
		return 0, true
	}
	v, err := money.Parse(s) // сотые км
	if err != nil || v > 100000 {
		return 0, false
	}
	return v * 10, true
}
