// Package money хранит и форматирует суммы. Суммы — целые числа в
// минимальных единицах (1 сом. = 100 дирамов, 1 $ = 100 центов), float не используется.
package money

import (
	"errors"
	"sort"
	"strconv"
	"strings"
)

// Коды валют.
const (
	TJS = "TJS"
	USD = "USD"
)

// Currencies — поддерживаемые валюты в порядке показа.
var Currencies = []string{TJS, USD}

const (
	nbsp  = " "
	minus = "−" // U+2212
)

// ValidCurrency сообщает, поддерживается ли валюта.
func ValidCurrency(c string) bool { return c == TJS || c == USD }

// Symbol возвращает подпись валюты: «сом.» или «$».
func Symbol(cur string) string {
	if cur == USD {
		return "$"
	}
	return "сом."
}

// Number форматирует число из минимальных единиц без валюты: «6 380», «1 250,50».
// Отрицательные числа получают знак «−».
func Number(minor int64) string {
	sign := ""
	if minor < 0 {
		sign = minus
		minor = -minor
	}
	whole := minor / 100
	frac := minor % 100
	s := sign + groupThousands(whole)
	if frac != 0 {
		s += "," + twoDigits(frac)
	}
	return s
}

// Format — сумма с валютой: «6 380 сом.», «320 $», «−14 сом.».
func Format(minor int64, cur string) string {
	return Number(minor) + nbsp + Symbol(cur)
}

// Signed — сумма со знаком всегда: «+3 120 сом.», «−650 сом.». Ноль без знака.
func Signed(minor int64, cur string) string {
	if minor > 0 {
		return "+" + Format(minor, cur)
	}
	return Format(minor, cur)
}

// Neg — расход со знаком «−» для положительной суммы: «−14». Без валюты.
func Neg(minor int64) string {
	if minor == 0 {
		return "0"
	}
	return Number(-minor)
}

func groupThousands(n int64) string {
	s := strconv.FormatInt(n, 10)
	if len(s) <= 3 {
		return s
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
	return b.String()
}

func twoDigits(n int64) string {
	if n < 10 {
		return "0" + strconv.FormatInt(n, 10)
	}
	return strconv.FormatInt(n, 10)
}

// ErrInvalid — ввод не похож на сумму.
var ErrInvalid = errors.New("неверная сумма")

// Parse разбирает ввод пользователя: «1 250,50», «1250.5», «6 380», «320».
// Пробелы (в т.ч. неразрывные) игнорируются, разделитель дробной части — запятая или точка.
// Возвращает сумму в минимальных единицах. Отрицательные суммы не допускаются.
func Parse(s string) (int64, error) {
	s = strings.TrimSpace(s)
	s = strings.TrimSuffix(strings.TrimSuffix(s, "сом."), "$")
	var b strings.Builder
	for _, r := range s {
		switch r {
		case ' ', ' ', ' ', '\t':
			continue
		case '.':
			b.WriteRune(',')
		default:
			b.WriteRune(r)
		}
	}
	t := b.String()
	if t == "" {
		return 0, ErrInvalid
	}
	whole, frac, hasFrac := strings.Cut(t, ",")
	if whole == "" {
		whole = "0"
	}
	if !digits(whole) || len(whole) > 12 {
		return 0, ErrInvalid
	}
	w, _ := strconv.ParseInt(whole, 10, 64)
	var f int64
	if hasFrac {
		if frac == "" || len(frac) > 2 || !digits(frac) {
			return 0, ErrInvalid
		}
		if len(frac) == 1 {
			frac += "0"
		}
		f, _ = strconv.ParseInt(frac, 10, 64)
	}
	return w*100 + f, nil
}

// Input форматирует сумму для поля ввода при правке: «1250,5» → «1250,50», «6380».
func Input(minor int64) string {
	if minor < 0 {
		return "-" + Input(-minor)
	}
	if minor%100 == 0 {
		return strconv.FormatInt(minor/100, 10)
	}
	return strconv.FormatInt(minor/100, 10) + "," + twoDigits(minor%100)
}

func digits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return s != ""
}

// Multi — суммы в нескольких валютах. Валюты никогда не складываются между собой.
type Multi map[string]int64

// Add прибавляет сумму в валюте.
func (m Multi) Add(cur string, minor int64) { m[cur] += minor }

// IsZero — все суммы нулевые.
func (m Multi) IsZero() bool {
	for _, v := range m {
		if v != 0 {
			return false
		}
	}
	return true
}

// Get возвращает сумму в валюте.
func (m Multi) Get(cur string) int64 { return m[cur] }

func (m Multi) curs() []string {
	cs := make([]string, 0, len(m))
	for c, v := range m {
		if v != 0 {
			cs = append(cs, c)
		}
	}
	sort.Slice(cs, func(i, j int) bool { return order(cs[i]) < order(cs[j]) })
	return cs
}

func order(c string) int {
	for i, x := range Currencies {
		if x == c {
			return i
		}
	}
	return 99
}

// Format — «10 000 сом. и 500 $». Пустое — «0 сом.».
func (m Multi) Format() string { return m.join(Format) }

// Signed — «+300 сом. и +20 $».
func (m Multi) Signed() string { return m.join(Signed) }

func (m Multi) join(f func(int64, string) string) string {
	cs := m.curs()
	if len(cs) == 0 {
		return f(0, TJS)
	}
	parts := make([]string, len(cs))
	for i, c := range cs {
		parts[i] = f(m[c], c)
	}
	return strings.Join(parts, " и ")
}
