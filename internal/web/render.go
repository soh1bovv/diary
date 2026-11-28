package web

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	assets "diary/web"

	"diary/internal/money"
	"diary/internal/ru"
)

func contextWith(r *http.Request, k, v any) context.Context {
	return context.WithValue(r.Context(), k, v)
}

// Renderer держит один набор всех шаблонов. Страница выбирается по имени через функцию embed.
type Renderer struct {
	t *template.Template
}

// NewRenderer разбирает все шаблоны из web/templates.
func NewRenderer() (*Renderer, error) {
	r := &Renderer{}
	t := template.New("").Funcs(Funcs()).Funcs(template.FuncMap{
		"embed": func(name string, data any) (template.HTML, error) {
			var b bytes.Buffer
			if err := r.t.ExecuteTemplate(&b, name, data); err != nil {
				return "", err
			}
			// Результат уже экранирован html/template.
			return template.HTML(b.String()), nil
		},
	})
	err := fs.WalkDir(assets.FS, "templates", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".html") {
			return err
		}
		b, err := fs.ReadFile(assets.FS, p)
		if err != nil {
			return err
		}
		if _, err := t.New(p).Parse(string(b)); err != nil {
			return fmt.Errorf("%s: %w", p, err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	r.t = t
	return r, nil
}

// Execute рисует шаблон в буфер и только потом пишет ответ (чтобы ошибка не оставила половину страницы).
func (r *Renderer) Execute(w io.Writer, name string, data any) error {
	var b bytes.Buffer
	if err := r.t.ExecuteTemplate(&b, name, data); err != nil {
		return err
	}
	_, err := b.WriteTo(w)
	return err
}

// MonthNav — переключатель месяца.
type MonthNav struct {
	Label   string
	PrevURL string
	NextURL string
}

// NewMonthNav строит переключатель для пути с сохранением остальных параметров запроса.
func NewMonthNav(path string, m time.Time, q url.Values) MonthNav {
	mk := func(t time.Time) string {
		v := url.Values{}
		for k, vs := range q {
			if k != "month" && k != "tx" {
				v[k] = vs
			}
		}
		v.Set("month", t.Format("2006-01"))
		return path + "?" + v.Encode()
	}
	return MonthNav{Label: ru.Month(m), PrevURL: mk(m.AddDate(0, -1, 0)), NextURL: mk(m.AddDate(0, 1, 0))}
}

// Funcs — функции шаблонов.
func Funcs() template.FuncMap {
	return template.FuncMap{
		"money":  money.Format,
		"tjs":    func(v int64) string { return money.Format(v, money.TJS) },
		"signed": money.Signed,
		"neg":    money.Neg,
		"num":    money.Number,
		"input":  money.Input,
		"multi":  func(m money.Multi) string { return m.Format() },
		// mshort — компактно для таблиц: сомони без подписи, доллары с «$».
		"mshort": func(m money.Multi) string {
			var parts []string
			if v := m.Get(money.TJS); v != 0 {
				parts = append(parts, money.Number(v))
			}
			if v := m.Get(money.USD); v != 0 {
				parts = append(parts, money.Format(v, money.USD))
			}
			return strings.Join(parts, " + ")
		},
		// kg — граммы в «76,4».
		"kg": func(g any) string { v := toInt64(g); return ru.Dec1((v + sign(v)*50) / 100) },
		// signkg — изменение веса со знаком: «−1,6», «+0,4», «0,0».
		"signkg": func(g any) string {
			v := toInt64(g)
			s := ru.Dec1((v + sign(v)*50) / 100)
			if v >= 50 {
				return "+" + s
			}
			return s
		},
		// pdate — дата YYYY-MM-DD в часовом поясе loc.
		"pdate": func(s string, loc *time.Location) time.Time {
			t, _ := time.ParseInLocation("2006-01-02", s, loc)
			return t
		},
		// rate — ставка из сотых долей процента: 1200 → «12», 1250 → «12,5».
		"rate": func(bp int64) string {
			s := money.Number(bp)
			if strings.Contains(s, ",") {
				s = strings.TrimSuffix(s, "0")
			}
			return s
		},
		// negcur — расход в таблице: «−14» для сомони, «−20 $» для долларов.
		"negcur": func(v int64, cur string) string {
			if cur == money.USD {
				return money.Format(-v, cur)
			}
			return money.Neg(v)
		},
		"dshort":    ru.DateShort,
		"dlong":     ru.DateLong,
		"dlongy":    func(t time.Time, ref time.Time) string { return ru.DateLongYear(t, ref.Year()) },
		"month":     ru.Month,
		"monthl":    ru.MonthLower,
		"monthp":    ru.MonthPrep,
		"monthname": ru.MonthName,
		"monthd":    ru.MonthDat,
		// signdec — десятые со знаком: −10 → «−1,0», 4 → «+0,4».
		"signdec": func(v any) string {
			n := toInt64(v)
			if n > 0 {
				return "+" + ru.Dec1(n)
			}
			return ru.Dec1(n)
		},
		"wd":     ru.WeekdayShort,
		"int":    func(v any) string { return ru.Int(toInt64(v)) },
		"dec1":   func(v any) string { return ru.Dec1(toInt64(v)) },
		"plural": func(n any, a, b, c string) string { return ru.Plural(toInt64(n), a, b, c) },
		"ymd":    func(t time.Time) string { return t.Format("2006-01-02") },
		"ym":     func(t time.Time) string { return t.Format("2006-01") },
		"icon": func(name string) template.HTML {
			return template.HTML(`<svg class="ic" aria-hidden="true" focusable="false"><use href="/static/icons.svg?v=` + AssetVersion + `#` + template.HTMLEscapeString(name) + `"></use></svg>`)
		},
		// asset — ссылка на статический файл с версией для долгого кеша.
		"asset": func(p string) string { return "/static/" + p + "?v=" + AssetVersion },
		"initial": func(s string) string {
			r, _ := utf8.DecodeRuneInString(strings.TrimSpace(s))
			if r == utf8.RuneError {
				return "?"
			}
			return string(unicode.ToUpper(r))
		},
		"firstline": func(s string) string { l, _, _ := strings.Cut(s, "\n"); return strings.TrimSpace(l) },
		"restlines": func(s string) string { _, rest, _ := strings.Cut(s, "\n"); return strings.TrimSpace(rest) },
		"pct": func(part, whole any) int64 {
			p, w := toInt64(part), toInt64(whole)
			if w <= 0 || p <= 0 {
				return 0
			}
			if p >= w {
				return 100
			}
			return p * 100 / w
		},
		"dict": func(kv ...any) map[string]any {
			m := map[string]any{}
			for i := 0; i+1 < len(kv); i += 2 {
				m[fmt.Sprint(kv[i])] = kv[i+1]
			}
			return m
		},
		"list": func(v ...any) []any { return v },
		"add":  func(a, b any) int64 { return toInt64(a) + toInt64(b) },
		"sub":  func(a, b any) int64 { return toInt64(a) - toInt64(b) },
		"mul":  func(a, b any) int64 { return toInt64(a) * toInt64(b) },
		"div": func(a, b any) int64 {
			bb := toInt64(b)
			if bb == 0 {
				return 0
			}
			return toInt64(a) / bb
		},
		"abs": func(a any) int64 {
			v := toInt64(a)
			if v < 0 {
				return -v
			}
			return v
		},
		"gt0":    func(a any) bool { return toInt64(a) > 0 },
		"lt0":    func(a any) bool { return toInt64(a) < 0 },
		"cursym": money.Symbol,
		"str":    func(v any) string { return fmt.Sprint(v) },
		"eqs":    func(a, b any) bool { return fmt.Sprint(a) == fmt.Sprint(b) },
		"has": func(set any, v any) bool {
			switch s := set.(type) {
			case map[int64]bool:
				return s[toInt64(v)]
			case map[string]bool:
				return s[fmt.Sprint(v)]
			}
			return false
		},
		"monthnav": NewMonthNav,
		"seq": func(n int) []int {
			out := make([]int, n)
			for i := range out {
				out[i] = i + 1
			}
			return out
		},
		// bdayPart: «03-14», 0 → «3» (месяц), 1 → «14» (день).
		"bdayPart": func(s string, i int) string {
			parts := strings.Split(s, "-")
			if len(parts) != 2 {
				return ""
			}
			return strings.TrimLeft(parts[i], "0")
		},
	}
}

// AssetVersion — короткий хеш всей статики; меняется, когда меняется любой файл в web/static.
var AssetVersion = func() string {
	h := sha256.New()
	_ = fs.WalkDir(assets.FS, "static", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(assets.FS, p)
		if err != nil {
			return err
		}
		h.Write([]byte(p))
		h.Write(b)
		return nil
	})
	return hex.EncodeToString(h.Sum(nil))[:12]
}()

func sign(v int64) int64 {
	if v < 0 {
		return -1
	}
	return 1
}

func toInt64(v any) int64 {
	switch x := v.(type) {
	case int:
		return int64(x)
	case int64:
		return x
	case int32:
		return int64(x)
	case float64:
		return int64(x)
	case uint:
		return int64(x)
	}
	return 0
}
