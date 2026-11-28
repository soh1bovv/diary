package contacts

import (
	"fmt"
	"math/rand/v2"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"diary/internal/ru"
)

// ListView — данные экрана «Контакты».
type ListView struct {
	Contacts []*Contact
	Total    int
	NoNote   int
	Tags     []Tag
	TagID    int64
	Query    string
	Filtered bool
}

// Filter отбирает контакты по тегу и строке поиска (имя и описание, без учёта регистра).
func Filter(all []*Contact, tagID int64, q string) []*Contact {
	q = strings.ToLower(strings.TrimSpace(q))
	var out []*Contact
	for _, c := range all {
		if tagID != 0 && !c.HasTag(tagID) {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(c.Name), q) && !strings.Contains(strings.ToLower(c.Description), q) && !strings.Contains(strings.ToLower(c.Note), q) {
			continue
		}
		out = append(out, c)
	}
	return out
}

// HasTag — есть ли у контакта тег.
func (c *Contact) HasTag(id int64) bool {
	for _, t := range c.Tags {
		if t.ID == id {
			return true
		}
	}
	return false
}

// TagSet — множество id тегов (для отметки чипов в форме).
func (c *Contact) TagSet() map[int64]bool {
	m := map[int64]bool{}
	for _, t := range c.Tags {
		m[t.ID] = true
	}
	return m
}

// TagLine — «Школа · Друзья».
func (c *Contact) TagLine() string {
	names := make([]string, len(c.Tags))
	for i, t := range c.Tags {
		names[i] = t.Name
	}
	return strings.Join(names, " · ")
}

// Summary — короткое описание для списков: первая строка «Кто это», а если там пусто — первая строка «Заметок».
func (c *Contact) Summary() string {
	for _, s := range []string{c.Description, c.Note} {
		if l, _, _ := strings.Cut(strings.TrimSpace(s), "\n"); strings.TrimSpace(l) != "" {
			return strings.TrimSpace(l)
		}
	}
	return ""
}

// HasNote — о человеке что-то записано («Кто это» или «Заметки»).
func (c *Contact) HasNote() bool { return c.Summary() != "" }

// BirthdayText — «14 марта» или пусто.
func (c *Contact) BirthdayText() string {
	m, d := c.BirthdayParts()
	if m == 0 {
		return ""
	}
	return strconv.Itoa(d) + " " + ru.MonthGen(time.Month(m))
}

// BirthdayParts — месяц и день рождения (0, 0 если не задан).
func (c *Contact) BirthdayParts() (int, int) {
	ms, ds, ok := strings.Cut(c.Birthday, "-")
	if !ok {
		return 0, 0
	}
	m, _ := strconv.Atoi(ms)
	d, _ := strconv.Atoi(ds)
	return m, d
}

// CountNoNote — сколько контактов без «Кто это».
func CountNoNote(all []*Contact) int {
	n := 0
	for _, c := range all {
		if !c.HasNote() {
			n++
		}
	}
	return n
}

// ParseBirthday собирает «MM-DD» из дня и месяца; пустые — пустая строка.
func ParseBirthday(day, month string) (string, error) {
	if day == "" && month == "" {
		return "", nil
	}
	d, err1 := strconv.Atoi(day)
	m, err2 := strconv.Atoi(month)
	if err1 != nil || err2 != nil || m < 1 || m > 12 || d < 1 {
		return "", fmt.Errorf("Укажите день и месяц рождения")
	}
	// 2024 — високосный: 29 февраля допустимо.
	if d > time.Date(2024, time.Month(m)+1, 0, 0, 0, 0, 0, time.UTC).Day() {
		return "", fmt.Errorf("В этом месяце нет такого дня")
	}
	return fmt.Sprintf("%02d-%02d", m, d), nil
}

// Validate проверяет форму контакта.
func (in *Input) Validate() string {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return "Введите имя"
	}
	if utf8.RuneCountInString(in.Name) > 200 {
		return "Слишком длинное имя"
	}
	for _, f := range []*string{&in.Phone, &in.Description, &in.Occupation, &in.HowMet, &in.Note} {
		*f = strings.TrimSpace(*f)
		if utf8.RuneCountInString(*f) > 5000 {
			return "Слишком длинный текст"
		}
	}
	return ""
}

// PickForMemory выбирает человека для «Случайной карточки»: сначала тех, о ком ничего не записано,
// кроме убранных «В архив» и исключённого id (кнопка «Пропустить»).
func PickForMemory(all []*Contact, exclude int64, r *rand.Rand) *Contact {
	var noNote, any []*Contact
	for _, c := range all {
		if c.MemorySkip || c.ID == exclude {
			continue
		}
		any = append(any, c)
		if !c.HasNote() {
			noNote = append(noNote, c)
		}
	}
	pool := noNote
	if len(pool) == 0 {
		pool = any
	}
	if len(pool) == 0 {
		// Если остался только исключённый — показываем его, чтобы карточка не пропадала.
		for _, c := range all {
			if !c.MemorySkip {
				return c
			}
		}
		return nil
	}
	return pool[r.IntN(len(pool))]
}

// Quiz — вопрос викторины.
type Quiz struct {
	Contact *Contact
	// Reverse: показываем описание и вспоминаем имя; иначе — имя и вспоминаем, кто это.
	Reverse bool
	Count   int
}

// PickQuiz выбирает вопрос викторины только из контактов с описанием.
func PickQuiz(all []*Contact, exclude int64, r *rand.Rand) *Quiz {
	var pool []*Contact
	for _, c := range all {
		if c.HasNote() {
			pool = append(pool, c)
		}
	}
	if len(pool) == 0 {
		return nil
	}
	cands := pool
	if len(pool) > 1 {
		cands = nil
		for _, c := range pool {
			if c.ID != exclude {
				cands = append(cands, c)
			}
		}
	}
	return &Quiz{Contact: cands[r.IntN(len(cands))], Reverse: r.IntN(2) == 1, Count: len(pool)}
}
