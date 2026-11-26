package health

import (
	"fmt"
	"html"
	"html/template"
	"strings"
)

// Bar — один столбик графика.
type Bar struct {
	Label string // «Ср» под столбиком
	Tip   string // подсказка при наведении
	Value int64
	// Strong — выделенный (сегодня); Dashed — незаконченный день (пунктирный контур).
	Strong, Dashed bool
}

const (
	chartW = 280.0
	chartH = 70.0 // высота области столбиков
	labelH = 18.0
)

// BarChart рисует столбики на SVG. ref > 0 — пунктирная горизонтальная линия (например, ваш расход).
func BarChart(bars []Bar, ref int64, label string) template.HTML {
	var max int64 = 1
	for _, b := range bars {
		if b.Value > max {
			max = b.Value
		}
	}
	if ref > max {
		max = ref
	}
	top := float64(max) * 1.08
	n := float64(len(bars))
	slot := chartW / n
	bw := slot * 0.62
	var sb strings.Builder
	fmt.Fprintf(&sb, `<svg class="chart" viewBox="0 0 %.0f %.0f" role="img" aria-label="%s">`, chartW, chartH+labelH, html.EscapeString(label))
	for i, b := range bars {
		x := slot*float64(i) + (slot-bw)/2
		h := float64(b.Value) / top * chartH
		if b.Value > 0 && h < 3 {
			h = 3
		}
		y := chartH - h
		fill := "var(--c-chart)"
		if b.Strong {
			fill = "var(--c-chart-strong)"
		}
		fmt.Fprintf(&sb, `<g class="bar" tabindex="0" data-tip="%s" aria-label="%s"><title>%s</title>`,
			html.EscapeString(b.Tip), html.EscapeString(b.Tip), html.EscapeString(b.Tip))
		// Невидимая полоса на всю высоту — удобная цель для наведения.
		fmt.Fprintf(&sb, `<rect x="%.1f" y="0" width="%.1f" height="%.0f" fill="transparent"/>`, slot*float64(i), slot, chartH)
		if b.Dashed {
			dh := h
			if dh < 8 {
				dh = chartH * 0.5
			}
			fmt.Fprintf(&sb, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" rx="3" fill="none" stroke="var(--c-chart)" stroke-width="1.2" stroke-dasharray="3 2"/>`, x+0.6, chartH-dh+0.6, bw-1.2, dh-1.2)
		} else if b.Value > 0 {
			fmt.Fprintf(&sb, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" rx="3" fill="%s"/>`, x, y, bw, h, fill)
		}
		sb.WriteString(`</g>`)
		fmt.Fprintf(&sb, `<text x="%.1f" y="%.0f" text-anchor="middle" class="chart-label">%s</text>`, slot*float64(i)+slot/2, chartH+labelH-4, html.EscapeString(b.Label))
	}
	if ref > 0 {
		y := chartH - float64(ref)/top*chartH
		fmt.Fprintf(&sb, `<line x1="0" x2="%.0f" y1="%.1f" y2="%.1f" stroke="var(--c-muted)" stroke-width="1" stroke-dasharray="3 3"/>`, chartW, y, y)
	}
	sb.WriteString(`</svg>`)
	return template.HTML(sb.String())
}

// LineChart рисует линию веса: 2 px, круглая точка на последнем значении.
// hollowStart — пустой кружок на первом значении (как в «Итогах месяца»).
func LineChart(values []int64, label string, hollowStart bool) template.HTML {
	var sb strings.Builder
	fmt.Fprintf(&sb, `<svg class="chart" viewBox="-6 -6 %.0f %.0f" role="img" aria-label="%s">`, chartW+12, chartH+12, html.EscapeString(label))
	if len(values) == 0 {
		sb.WriteString(`</svg>`)
		return template.HTML(sb.String())
	}
	min, max := values[0], values[0]
	for _, v := range values {
		if v < min {
			min = v
		}
		if v > max {
			max = v
		}
	}
	span := float64(max - min)
	if span == 0 {
		span = 1
	}
	pt := func(i int, v int64) (float64, float64) {
		x := chartW
		if len(values) > 1 {
			x = chartW * float64(i) / float64(len(values)-1)
		}
		y := chartH / 2
		if max != min {
			y = (1 - float64(v-min)/span) * chartH
		}
		return x, y
	}
	if len(values) > 1 {
		sb.WriteString(`<polyline fill="none" stroke="var(--c-chart-strong)" stroke-width="2" stroke-linejoin="round" stroke-linecap="round" vector-effect="non-scaling-stroke" points="`)
		for i, v := range values {
			x, y := pt(i, v)
			fmt.Fprintf(&sb, "%.1f,%.1f ", x, y)
		}
		sb.WriteString(`"/>`)
		if hollowStart {
			x, y := pt(0, values[0])
			fmt.Fprintf(&sb, `<circle cx="%.1f" cy="%.1f" r="3.5" fill="#fff" stroke="var(--c-chart-strong)" stroke-width="1.5"/>`, x, y)
		}
	}
	x, y := pt(len(values)-1, values[len(values)-1])
	fmt.Fprintf(&sb, `<circle cx="%.1f" cy="%.1f" r="4" fill="var(--c-chart-strong)"/>`, x, y)
	sb.WriteString(`</svg>`)
	return template.HTML(sb.String())
}
