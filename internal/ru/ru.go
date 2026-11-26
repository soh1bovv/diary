// Package ru — русские даты, числа и склонения для интерфейса.
package ru

import (
	"strconv"
	"strings"
	"time"
)

const nbsp = " "

var monthsNom = [...]string{"Январь", "Февраль", "Март", "Апрель", "Май", "Июнь", "Июль", "Август", "Сентябрь", "Октябрь", "Ноябрь", "Декабрь"}
var monthsGen = [...]string{"января", "февраля", "марта", "апреля", "мая", "июня", "июля", "августа", "сентября", "октября", "ноября", "декабря"}
var monthsShort = [...]string{"янв.", "февр.", "марта", "апр.", "мая", "июня", "июля", "авг.", "сент.", "окт.", "нояб.", "дек."}
var monthsPrep = [...]string{"январе", "феврале", "марте", "апреле", "мае", "июне", "июле", "августе", "сентябре", "октябре", "ноябре", "декабре"}
var weekdays = [...]string{"Воскресенье", "Понедельник", "Вторник", "Среда", "Четверг", "Пятница", "Суббота"}
var weekdaysShort = [...]string{"Вс", "Пн", "Вт", "Ср", "Чт", "Пт", "Сб"}

// DateShort — «24 нояб.» для списков.
func DateShort(t time.Time) string {
	return strconv.Itoa(t.Day()) + nbsp + monthsShort[t.Month()-1]
}

// DateLong — «24 ноября» для подробностей.
func DateLong(t time.Time) string {
	return strconv.Itoa(t.Day()) + nbsp + monthsGen[t.Month()-1]
}

// DateLongYear — «14 марта 2027»; год показывается, только если он не равен ref.
func DateLongYear(t time.Time, refYear int) string {
	if t.Year() == refYear {
		return DateLong(t)
	}
	return DateLong(t) + " " + strconv.Itoa(t.Year())
}

// Month — «Ноябрь 2026».
func Month(t time.Time) string {
	return monthsNom[t.Month()-1] + " " + strconv.Itoa(t.Year())
}

// MonthLower — «ноябрь 2026» (для «Расходы за ноябрь 2026»).
func MonthLower(t time.Time) string {
	return strings.ToLower(monthsNom[t.Month()-1]) + " " + strconv.Itoa(t.Year())
}

// MonthName — «Ноябрь».
func MonthName(t time.Time) string { return monthsNom[t.Month()-1] }

// MonthPrep — «ноябре» (для «Потрачено в ноябре»).
func MonthPrep(t time.Time) string { return monthsPrep[t.Month()-1] }

var monthsDat = [...]string{"январю", "февралю", "марту", "апрелю", "маю", "июню", "июлю", "августу", "сентябрю", "октябрю", "ноябрю", "декабрю"}

// MonthDat — «октябрю» (для «+300 к октябрю»).
func MonthDat(t time.Time) string { return monthsDat[t.Month()-1] }

// MonthGen — «ноября».
func MonthGen(m time.Month) string { return monthsGen[m-1] }

// Weekday — «Вторник».
func Weekday(t time.Time) string { return weekdays[t.Weekday()] }

// WeekdayShort — «Вт».
func WeekdayShort(t time.Time) string { return weekdaysShort[t.Weekday()] }

// DayTitle — «Вторник, 24 ноября».
func DayTitle(t time.Time) string { return Weekday(t) + ", " + DateLong(t) }

// Int — «6 840» с неразрывным пробелом между тысячами.
func Int(n int64) string {
	sign := ""
	if n < 0 {
		sign = "−"
		n = -n
	}
	s := strconv.FormatInt(n, 10)
	if len(s) <= 3 {
		return sign + s
	}
	var b strings.Builder
	pre := len(s) % 3
	if pre > 0 {
		b.WriteString(s[:pre])
	}
	for i := pre; i < len(s); i += 3 {
		if b.Len() > 0 {
			b.WriteString(nbsp)
		}
		b.WriteString(s[i : i+3])
	}
	return sign + b.String()
}

// Dec1 форматирует число в десятых долях: 764 → «76,4», -16 → «−1,6».
func Dec1(tenths int64) string {
	sign := ""
	if tenths < 0 {
		sign = "−"
		tenths = -tenths
	}
	return sign + Int(tenths/10) + "," + strconv.FormatInt(tenths%10, 10)
}

// Plural выбирает форму слова: Plural(7, "контакт", "контакта", "контактов") → «контактов».
func Plural(n int64, one, few, many string) string {
	if n < 0 {
		n = -n
	}
	n10, n100 := n%10, n%100
	switch {
	case n10 == 1 && n100 != 11:
		return one
	case n10 >= 2 && n10 <= 4 && (n100 < 12 || n100 > 14):
		return few
	default:
		return many
	}
}

// Greeting — приветствие по времени суток.
func Greeting(t time.Time) string {
	h := t.Hour()
	switch {
	case h >= 5 && h < 12:
		return "Доброе утро"
	case h >= 12 && h < 18:
		return "Добрый день"
	case h >= 18 && h < 23:
		return "Добрый вечер"
	default:
		return "Доброй ночи"
	}
}
