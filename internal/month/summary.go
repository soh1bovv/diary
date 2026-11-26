// Package month — «Итоги месяца»: вывод одним предложением, плитки, карточки и лента событий.
package month

import (
	"strings"

	"diary/internal/money"
	"diary/internal/ru"
)

// Facts — входные данные для вывода месяца. Деньги — сомони, вес — граммы, самочувствие — десятые.
type Facts struct {
	PrevMonthPrep string // «октябре»

	HasMoney         bool
	Income, Expense  int64
	HasPrevExpense   bool
	PrevExpense      int64
	ExhaustedBudgets []string

	HasWeight   bool
	WeightDelta int64

	HasSteps     bool
	StepsAvg     int64
	HasPrevSteps bool
	PrevSteps    int64

	HasMood     bool
	Mood        int64
	HasPrevMood bool
	PrevMood    int64
}

// maxParts — не больше трёх наблюдений в предложении, чтобы оно читалось.
const maxParts = 3

// Summary собирает вывод месяца одним предложением. Формулировки спокойные, без оценок и советов;
// «Хороший месяц» — только когда вы в плюсе и ни один бюджет не исчерпан (как в макете).
func Summary(f Facts) string {
	var parts []string
	add := func(s string) {
		if s != "" && len(parts) < maxParts {
			parts = append(parts, s)
		}
	}
	balance := f.Income - f.Expense
	if f.HasMoney {
		switch {
		case f.Income == 0 && f.HasPrevExpense:
			add(expenseVsPrev(f))
		case balance > 0:
			add("вы в плюсе на " + money.Format(balance, money.TJS))
		case balance < 0:
			add("расходы больше доходов на " + money.Format(-balance, money.TJS))
		default:
			add("доходы и расходы сошлись")
		}
	}
	switch len(f.ExhaustedBudgets) {
	case 0:
	case 1:
		add("бюджет «" + f.ExhaustedBudgets[0] + "» исчерпан")
	default:
		add("исчерпаны бюджеты: " + strings.Join(f.ExhaustedBudgets, ", "))
	}
	if f.HasWeight {
		switch d := f.WeightDelta; {
		case d <= -100:
			add("вес снизился на " + kg(-d) + " кг")
		case d >= 100:
			add("вес вырос на " + kg(d) + " кг")
		default:
			add("вес почти не изменился")
		}
	}
	if f.HasMood {
		switch {
		case !f.HasPrevMood:
			add("среднее самочувствие " + ru.Dec1(f.Mood) + " из 5")
		case f.Mood > f.PrevMood:
			add("самочувствие выше, чем в " + f.PrevMonthPrep)
		case f.Mood < f.PrevMood:
			add("самочувствие ниже, чем в " + f.PrevMonthPrep)
		default:
			add("самочувствие как в " + f.PrevMonthPrep)
		}
	}
	if f.HasSteps {
		add("в среднем " + ru.Int(f.StepsAvg) + " " + ru.Plural(f.StepsAvg, "шаг", "шага", "шагов") + " в день")
	}
	if len(parts) == 0 {
		return ""
	}
	s := strings.Join(parts, ", ")
	if f.HasMoney && balance > 0 && f.Income > 0 && len(f.ExhaustedBudgets) == 0 {
		return "Хороший месяц: " + s + "."
	}
	return upperFirst(s) + "."
}

func expenseVsPrev(f Facts) string {
	if f.PrevExpense <= 0 {
		return "потрачено " + money.Format(f.Expense, money.TJS)
	}
	p := PctChange(f.Expense, f.PrevExpense)
	switch {
	case p <= -1:
		return "потрачено на " + ru.Int(-p) + " % меньше, чем в " + f.PrevMonthPrep
	case p >= 1:
		return "потрачено на " + ru.Int(p) + " % больше, чем в " + f.PrevMonthPrep
	default:
		return "потрачено столько же, сколько в " + f.PrevMonthPrep
	}
}

// PctChange — изменение в процентах, округлённое: (cur − prev) / prev.
func PctChange(cur, prev int64) int64 {
	if prev == 0 {
		return 0
	}
	d := (cur - prev) * 100
	if d >= 0 {
		return (d + prev/2) / prev
	}
	return -((-d + prev/2) / prev)
}

func kg(g int64) string { return ru.Dec1((g + 50) / 100) }

func upperFirst(s string) string {
	for i, r := range s {
		return strings.ToUpper(string(r)) + s[i+len(string(r)):]
	}
	return s
}
