package finance

import (
	"database/sql"
	"testing"
	"time"

	"diary/internal/db"
	"diary/internal/money"
)

func d(y int, m time.Month, day int) time.Time { return time.Date(y, m, day, 0, 0, 0, 0, dush) }

func TestSubscriptionsMonthly(t *testing.T) {
	// Макет: 39 (месяц) + 300 (год) + 60 (месяц) = 124 сом. в месяц.
	subs := []Subscription{
		{Name: "Музыка", Amount: 3900, Currency: money.TJS, Period: "month"},
		{Name: "Облако для фото", Amount: 30000, Currency: money.TJS, Period: "year"},
		{Name: "Мобильная связь", Amount: 6000, Currency: money.TJS, Period: "month"},
		{Name: "Сервис", Amount: 1200, Currency: money.USD, Period: "year"},
	}
	tests := []struct {
		i    int
		want int64
	}{{0, 3900}, {1, 2500}, {2, 6000}, {3, 100}}
	for _, tt := range tests {
		if got := subs[tt.i].Monthly(); got != tt.want {
			t.Errorf("%s: %d, ожидалось %d", subs[tt.i].Name, got, tt.want)
		}
	}
	m := SubsMonthly(subs)
	if m.Get(money.TJS) != 12400 || m.Get(money.USD) != 100 {
		t.Fatalf("итог в месяц: %v", m)
	}
}

func TestSubscriptionNextCharge(t *testing.T) {
	today := d(2026, 11, 24)
	tests := []struct {
		next, period, want string
	}{
		{"2026-12-02", "month", "2026-12-02"},
		{"2026-11-24", "month", "2026-11-24"},
		{"2026-10-02", "month", "2026-12-02"},
		{"2026-01-31", "month", "2026-11-30"},
		{"2025-03-14", "year", "2027-03-14"},
	}
	for _, tt := range tests {
		x := Subscription{NextChargeOn: tt.next, Period: tt.period}
		if got := x.NextCharge(today).Format("2006-01-02"); got != tt.want {
			t.Errorf("%s %s: %s, ожидалось %s", tt.next, tt.period, got, tt.want)
		}
	}
}

func TestLoanRemaining(t *testing.T) {
	tests := []struct {
		initial, paid, remaining, pct int64
	}{{1500000, 600000, 900000, 40}, {500000, 180000, 320000, 36}, {360000, 180000, 180000, 50}, {100, 0, 100, 0}, {100, 150, 0, 100}}
	for _, tt := range tests {
		l := Loan{InitialAmount: tt.initial, Paid: tt.paid}
		if l.Remaining() != tt.remaining || l.PaidPct() != tt.pct {
			t.Errorf("кредит %d/%d: остаток %d (%d%%)", tt.paid, tt.initial, l.Remaining(), l.PaidPct())
		}
	}
	l := Loan{InitialAmount: 1000, PaymentDay: 15}
	for _, tt := range []struct {
		today time.Time
		want  string
	}{{d(2026, 11, 24), "2026-12-15"}, {d(2026, 11, 15), "2026-11-15"}, {d(2026, 11, 3), "2026-11-15"}} {
		if got := l.NextPayment(tt.today).Format("2006-01-02"); got != tt.want {
			t.Errorf("следующий платёж от %s: %s", tt.today.Format("2006-01-02"), got)
		}
	}
	l.PaymentDay = 31
	if got := l.NextPayment(d(2027, 2, 10)).Format("2006-01-02"); got != "2027-02-28" {
		t.Errorf("31-е в феврале: %s", got)
	}
}

func TestLoanPaymentsStore(t *testing.T) {
	f := setup(t)
	ok, err := f.svc.Store.SaveLoan(f.ctx, f.uid, 0, Loan{Name: "Потребительский кредит", Bank: "Ориёнбонк", InitialAmount: 1500000, MonthlyPayment: 100000, PaymentDay: 15}, 500000, "2026-10-01")
	if err != nil || !ok {
		t.Fatal(err)
	}
	ls, _ := f.svc.Store.Loans(f.ctx, f.uid)
	pid, _ := f.svc.Store.AddLoanPayment(f.ctx, f.uid, ls[0].ID, 100000, "2026-11-15", sql.NullInt64{})
	ls, _ = f.svc.Store.Loans(f.ctx, f.uid)
	if ls[0].Remaining() != 900000 || ls[0].PaidPct() != 40 {
		t.Fatalf("остаток %d, %d%%", ls[0].Remaining(), ls[0].PaidPct())
	}
	f.svc.Store.SoftDelete(f.ctx, "loan_payments", f.uid, pid)
	ls, _ = f.svc.Store.Loans(f.ctx, f.uid)
	if ls[0].Remaining() != 1000000 {
		t.Fatalf("удалённый платёж учтён: %d", ls[0].Remaining())
	}
}

func TestDebtRepayments(t *testing.T) {
	f := setup(t)
	misha := f.contact("Миша")
	if ok, _ := f.svc.Store.SaveDebt(f.ctx, f.uid, 0, Debt{ContactID: misha, Direction: TheyOweMe, Amount: 50000, Currency: money.TJS, BorrowedOn: "2026-11-12"}); !ok {
		t.Fatal("долг не создан")
	}
	ds, _ := f.svc.Store.Debts(f.ctx, f.uid, 0)
	id := ds[0].ID
	steps := []struct {
		amount, remaining int64
		closed            bool
	}{{10000, 40000, false}, {10000, 30000, false}, {30000, 0, true}}
	for _, s := range steps {
		if rid, _ := f.svc.Store.AddRepayment(f.ctx, f.uid, id, s.amount, "2026-11-20", sql.NullInt64{}); rid == 0 {
			t.Fatal("возврат не записан")
		}
		dd, _ := f.svc.Store.Debt(f.ctx, f.uid, id)
		if dd.Remaining() != s.remaining || dd.Closed() != s.closed {
			t.Fatalf("после возврата %d: остаток %d, закрыт %v", s.amount, dd.Remaining(), dd.Closed())
		}
	}
	all, _ := f.svc.Store.Debts(f.ctx, f.uid, 0)
	g := GroupDebts(all)
	if len(g.TheyOwe) != 0 || len(g.Closed) != 1 {
		t.Fatal("закрытый долг должен уйти из активных")
	}
	// Долг без контакта и с чужим контактом не создаётся.
	if ok, _ := f.svc.Store.SaveDebt(f.ctx, f.uid, 0, Debt{ContactID: 0, Direction: IOwe, Amount: 1, Currency: money.TJS, BorrowedOn: "2026-11-01"}); ok {
		t.Fatal("долг без контакта")
	}
}

func TestGroupDebtsTotals(t *testing.T) {
	g := GroupDebts([]Debt{
		{Direction: TheyOweMe, Amount: 50000, Repaid: 20000, Currency: money.TJS},
		{Direction: TheyOweMe, Amount: 2000, Currency: money.USD},
		{Direction: IOwe, Amount: 30000, Currency: money.TJS},
	})
	if g.TheyOweTotal.Get(money.TJS) != 30000 || g.TheyOweTotal.Get(money.USD) != 2000 || g.IOweTotal.Get(money.TJS) != 30000 {
		t.Fatalf("итоги долгов: %v / %v", g.TheyOweTotal, g.IOweTotal)
	}
}

func TestDepositEstimate(t *testing.T) {
	tests := []struct {
		dep  Deposit
		want int64
		end  string
	}{
		{Deposit{Amount: 1000000, RateBP: 1200, TermMonths: 12, OpenedOn: "2026-09-10"}, 120000, "2027-09-10"},
		{Deposit{Amount: 50000, RateBP: 400, TermMonths: 6, OpenedOn: "2026-10-10"}, 1000, "2027-04-10"},
	}
	for _, tt := range tests {
		if got := tt.dep.Estimate(); got != tt.want {
			t.Errorf("оценка %d, ожидалось %d", got, tt.want)
		}
		if got := tt.dep.EndsOn(dush).Format("2006-01-02"); got != tt.end {
			t.Errorf("окончание %s", got)
		}
	}
}

func (f *fx) contact(name string) int64 {
	res, err := f.d.Exec(`INSERT INTO contacts(user_id, name, created_at) VALUES(?, ?, ?)`, f.uid, name, db.Now())
	if err != nil {
		f.t.Fatal(err)
	}
	id, _ := res.LastInsertId()
	return id
}

func TestIsolationMore(t *testing.T) {
	f := setup(t)
	a := f.uid
	st := f.svc.Store
	misha := f.contact("Миша")
	st.SaveDebt(f.ctx, a, 0, Debt{ContactID: misha, Direction: TheyOweMe, Amount: 500, Currency: money.TJS, BorrowedOn: "2026-11-01"})
	st.SaveLoan(f.ctx, a, 0, Loan{Name: "Кредит", InitialAmount: 1000, MonthlyPayment: 100}, 0, "2026-11-01")
	st.SaveDeposit(f.ctx, a, 0, Deposit{Bank: "Эсхата", Amount: 1000, Currency: money.TJS, TermMonths: 6, OpenedOn: "2026-11-01"})
	st.SaveSubscription(f.ctx, a, 0, Subscription{Name: "Музыка", Amount: 3900, Period: "month", NextChargeOn: "2026-12-02", AccountID: f.accs[0].ID})
	aAcc := f.accs[0].ID
	debtsA, _ := st.Debts(f.ctx, a, 0)
	loansA, _ := st.Loans(f.ctx, a)
	depsA, _ := st.Deposits(f.ctx, a)
	subsA, _ := st.Subscriptions(f.ctx, a)

	b := f.user("b")
	if ds, _ := st.Debts(f.ctx, b, 0); len(ds) != 0 {
		t.Fatal("Б видит долги А")
	}
	if ls, _ := st.Loans(f.ctx, b); len(ls) != 0 {
		t.Fatal("Б видит кредиты А")
	}
	if ds, _ := st.Deposits(f.ctx, b); len(ds) != 0 {
		t.Fatal("Б видит депозиты А")
	}
	if ss, _ := st.Subscriptions(f.ctx, b); len(ss) != 0 {
		t.Fatal("Б видит подписки А")
	}
	if got, _ := st.Debt(f.ctx, b, debtsA[0].ID); got != nil {
		t.Fatal("Б открыл долг А")
	}
	if got, _ := st.Loan(f.ctx, b, loansA[0].ID); got != nil {
		t.Fatal("Б открыл кредит А")
	}
	if rid, _ := st.AddRepayment(f.ctx, b, debtsA[0].ID, 100, "2026-11-02", sql.NullInt64{}); rid != 0 {
		t.Fatal("Б записал возврат по долгу А")
	}
	if pid, _ := st.AddLoanPayment(f.ctx, b, loansA[0].ID, 100, "2026-11-02", sql.NullInt64{}); pid != 0 {
		t.Fatal("Б записал платёж по кредиту А")
	}
	if ok, _ := st.SaveDebt(f.ctx, b, 0, Debt{ContactID: misha, Direction: IOwe, Amount: 1, Currency: money.TJS, BorrowedOn: "2026-11-01"}); ok {
		t.Fatal("Б создал долг с контактом А")
	}
	if ok, _ := st.SaveSubscription(f.ctx, b, 0, Subscription{Name: "x", Amount: 1, Period: "month", NextChargeOn: "2026-12-01", AccountID: aAcc}); ok {
		t.Fatal("Б создал подписку на счёт А")
	}
	for table, id := range map[string]int64{"debts": debtsA[0].ID, "loans": loansA[0].ID, "deposits": depsA[0].ID, "subscriptions": subsA[0].ID} {
		if ok, _ := st.SoftDelete(f.ctx, table, b, id); ok {
			t.Fatalf("Б удалил %s А", table)
		}
	}
	if ok, _ := st.SaveDeposit(f.ctx, b, depsA[0].ID, Deposit{Bank: "x", Amount: 1, Currency: money.TJS, TermMonths: 1, OpenedOn: "2026-11-01"}); ok {
		t.Fatal("Б изменил депозит А")
	}
}
