package health

import (
	"strconv"

	"diary/internal/ru"
)

// MealName — «Завтрак».
func (f Food) MealName() string { return MealName(f.Meal) }

// FatText — «18» или «18,5».
func (p Profile) FatText() string {
	if p.FatTenths%10 == 0 {
		return strconv.FormatInt(p.FatTenths/10, 10)
	}
	return ru.Dec1(p.FatTenths)
}

// KgText — «76,4» из граммов.
func KgText(g int64) string { return ru.Dec1((g + 50) / 100) }
