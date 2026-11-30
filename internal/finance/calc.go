package finance

import (
	"time"

	"diary/internal/money"
)

// ---------- Депозиты ----------

// Estimate — оценка процентов к концу срока: сумма × ставка × срок / 12 (простые проценты).
// 10 000 сом. под 12 % на 12 месяцев → 1 200 сом.
func (d Deposit) Estimate() int64 {
	return d.Amount * d.RateBP * d.TermMonths / (12 * 10000)
}

// EndsOn — дата окончания срока.
func (d Deposit) EndsOn(loc *time.Location) time.Time {
	return ParseDate(d.OpenedOn, loc).AddDate(0, int(d.TermMonths), 0)
}

// DepositsTotal — «Всего на депозитах» по валютам.
func DepositsTotal(ds []Deposit) money.Multi {
	m := money.Multi{}
	for _, d := range ds {
		m.Add(d.Currency, d.Amount)
	}
	return m
}

// ---------- Подписки ----------

// Monthly — стоимость в месяц: годовые делятся на 12.
func (x Subscription) Monthly() int64 {
	if x.Period == "year" {
		return x.Amount / 12
	}
	return x.Amount
}

// NextCharge — ближайшее списание не раньше today: сохранённая дата сдвигается на период вперёд.
// Сами списания автоматически не создаются.
func (x Subscription) NextCharge(today time.Time) time.Time {
	start := ParseDate(x.NextChargeOn, today.Location())
	if start.IsZero() {
		return start
	}
	step := 1
	if x.Period == "year" {
		step = 12
	}
	// Считаем от исходной даты, чтобы 31-е число не «сползало» после короткого месяца.
	d := start
	for k := 1; d.Before(today) && k < 1200; k++ {
		d = addMonthsClamped(start, k*step)
	}
	return d
}

// NextAfterPayment — дата следующего списания после оплаты: ближайшее списание (не раньше today)
// сдвигается на один период вперёд.
func NextAfterPayment(x Subscription, today time.Time) time.Time {
	cur := x.NextCharge(today)
	if x.Period == "year" {
		return addMonthsClamped(cur, 12)
	}
	return addMonthsClamped(cur, 1)
}

// SubsMonthly — «Подписки в месяц» по валютам.
func SubsMonthly(xs []Subscription) money.Multi {
	m := money.Multi{}
	for _, x := range xs {
		m.Add(x.Currency, x.Monthly())
	}
	return m
}

// addMonthsClamped прибавляет месяцы, не перескакивая в следующий месяц (31 января + 1 = 28/29 февраля).
func addMonthsClamped(t time.Time, n int) time.Time {
	y, m, d := t.Date()
	first := time.Date(y, m+time.Month(n), 1, 0, 0, 0, 0, t.Location())
	last := first.AddDate(0, 1, -1).Day()
	if d > last {
		d = last
	}
	return time.Date(first.Year(), first.Month(), d, 0, 0, 0, 0, t.Location())
}

// ---------- Кредиты ----------

// Remaining — остаток = изначальная сумма − платежи (не меньше нуля).
func (l Loan) Remaining() int64 {
	if r := l.InitialAmount - l.Paid; r > 0 {
		return r
	}
	return 0
}

// PaidPct — выплачено в процентах.
func (l Loan) PaidPct() int64 {
	if l.InitialAmount <= 0 {
		return 0
	}
	if l.Paid >= l.InitialAmount {
		return 100
	}
	return l.Paid * 100 / l.InitialAmount
}

// NextPayment — ближайшая дата платежа по дню месяца (нулевое время, если день не задан или кредит выплачен).
func (l Loan) NextPayment(today time.Time) time.Time {
	if l.PaymentDay <= 0 || l.Remaining() == 0 {
		return time.Time{}
	}
	d := clampDay(today.Year(), today.Month(), int(l.PaymentDay), today.Location())
	if d.Before(today) {
		n := today.AddDate(0, 0, -today.Day()+1).AddDate(0, 1, 0)
		d = clampDay(n.Year(), n.Month(), int(l.PaymentDay), today.Location())
	}
	return d
}

func clampDay(y int, m time.Month, day int, loc *time.Location) time.Time {
	last := time.Date(y, m+1, 0, 0, 0, 0, 0, loc).Day()
	if day > last {
		day = last
	}
	return time.Date(y, m, day, 0, 0, 0, 0, loc)
}

// ---------- Долги ----------

// Remaining — остаток долга = сумма − возвраты (не меньше нуля).
func (d Debt) Remaining() int64 {
	if r := d.Amount - d.Repaid; r > 0 {
		return r
	}
	return 0
}

// Closed — долг возвращён полностью.
func (d Debt) Closed() bool { return d.Remaining() == 0 }

// RepaidPct — возвращено в процентах.
func (d Debt) RepaidPct() int64 {
	if d.Amount <= 0 {
		return 0
	}
	if d.Repaid >= d.Amount {
		return 100
	}
	return d.Repaid * 100 / d.Amount
}

// TheyOwe — «мне должны».
func (d Debt) TheyOwe() bool { return d.Direction == TheyOweMe }

// DebtGroups — активные и закрытые долги по направлениям.
type DebtGroups struct {
	TheyOwe, IOwe           []Debt
	TheyOweTotal, IOweTotal money.Multi
	Closed                  []Debt
}

// GroupDebts раскладывает долги: закрытые уходят из активных.
func GroupDebts(ds []Debt) DebtGroups {
	g := DebtGroups{TheyOweTotal: money.Multi{}, IOweTotal: money.Multi{}}
	for _, d := range ds {
		switch {
		case d.Closed():
			g.Closed = append(g.Closed, d)
		case d.TheyOwe():
			g.TheyOwe = append(g.TheyOwe, d)
			g.TheyOweTotal.Add(d.Currency, d.Remaining())
		default:
			g.IOwe = append(g.IOwe, d)
			g.IOweTotal.Add(d.Currency, d.Remaining())
		}
	}
	return g
}
