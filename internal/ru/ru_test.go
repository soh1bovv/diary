package ru

import (
	"strings"
	"testing"
	"time"
)

func sp(s string) string { return strings.ReplaceAll(s, " ", " ") }

func d(y int, m time.Month, day int) time.Time { return time.Date(y, m, day, 12, 0, 0, 0, time.UTC) }

func TestDates(t *testing.T) {
	tests := []struct {
		name string
		got  string
		want string
	}{
		{"short nov", DateShort(d(2026, 11, 24)), sp("24 нояб.")},
		{"short may", DateShort(d(2026, 5, 1)), sp("1 мая")},
		{"short sep", DateShort(d(2026, 9, 9)), sp("9 сент.")},
		{"long", DateLong(d(2026, 11, 24)), sp("24 ноября")},
		{"long march", DateLong(d(2027, 3, 14)), sp("14 марта")},
		{"long year same", DateLongYear(d(2026, 12, 2), 2026), sp("2 декабря")},
		{"long year other", DateLongYear(d(2027, 3, 14), 2026), sp("14 марта") + " 2027"},
		{"month", Month(d(2026, 11, 1)), "Ноябрь 2026"},
		{"month lower", MonthLower(d(2026, 11, 1)), "ноябрь 2026"},
		{"month prep", MonthPrep(d(2026, 11, 1)), "ноябре"},
		{"weekday", DayTitle(d(2026, 11, 24)), "Вторник, " + sp("24 ноября")},
		{"weekday short", WeekdayShort(d(2026, 11, 25)), "Ср"},
	}
	for _, tt := range tests {
		if tt.got != tt.want {
			t.Errorf("%s: got %q want %q", tt.name, tt.got, tt.want)
		}
	}
}

func TestNumbers(t *testing.T) {
	tests := []struct {
		got, want string
	}{
		{Int(6840), sp("6 840")},
		{Int(999), "999"},
		{Int(1000000), sp("1 000 000")},
		{Int(-331), "−331"},
		{Dec1(764), "76,4"},
		{Dec1(780), "78,0"},
		{Dec1(-16), "−1,6"},
		{Dec1(12345), sp("1 234,5")},
	}
	for _, tt := range tests {
		if tt.got != tt.want {
			t.Errorf("got %q want %q", tt.got, tt.want)
		}
	}
}

func TestPlural(t *testing.T) {
	tests := []struct {
		n    int64
		want string
	}{
		{1, "контакт"}, {2, "контакта"}, {4, "контакта"}, {5, "контактов"}, {7, "контактов"},
		{11, "контактов"}, {12, "контактов"}, {21, "контакт"}, {22, "контакта"}, {111, "контактов"}, {0, "контактов"},
	}
	for _, tt := range tests {
		if got := Plural(tt.n, "контакт", "контакта", "контактов"); got != tt.want {
			t.Errorf("Plural(%d)=%q want %q", tt.n, got, tt.want)
		}
	}
}

func TestGreeting(t *testing.T) {
	tests := []struct {
		h    int
		want string
	}{{4, "Доброй ночи"}, {5, "Доброе утро"}, {11, "Доброе утро"}, {12, "Добрый день"}, {18, "Добрый вечер"}, {23, "Доброй ночи"}}
	for _, tt := range tests {
		if got := Greeting(time.Date(2026, 1, 1, tt.h, 0, 0, 0, time.UTC)); got != tt.want {
			t.Errorf("Greeting(%d)=%q", tt.h, got)
		}
	}
}
