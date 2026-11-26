package finance

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"diary/internal/db"
	"diary/internal/money"
)

var dush, _ = time.LoadLocation("Asia/Dushanbe")

type fx struct {
	t    *testing.T
	ctx  context.Context
	d    *sql.DB
	svc  *Service
	uid  int64
	accs []Account
	cats map[string]int64
}

func setup(t *testing.T) *fx {
	d := db.OpenTest(t)
	f := &fx{t: t, ctx: context.Background(), d: d, svc: &Service{Store: &Store{DB: d}, Loc: dush}}
	f.uid = f.user("a")
	return f
}

func (f *fx) user(name string) int64 {
	res, err := f.d.Exec(`INSERT INTO users(name, name_key, pass_hash, created_at) VALUES(?, ?, 'x', ?)`, name, name, db.Now())
	if err != nil {
		f.t.Fatal(err)
	}
	id, _ := res.LastInsertId()
	tx, _ := f.d.Begin()
	if err := InitUser(f.ctx, tx, id); err != nil {
		f.t.Fatal(err)
	}
	tx.Commit()
	f.accs, _ = f.svc.Store.Accounts(f.ctx, id)
	f.cats = map[string]int64{}
	for _, k := range []string{Expense, Income} {
		cs, _ := f.svc.Store.Categories(f.ctx, id, k)
		for _, c := range cs {
			f.cats[c.Name] = c.ID
		}
	}
	return id
}

func (f *fx) add(kind, cat string, acc int, amount int64, date, note string) int64 {
	f.t.Helper()
	id, ok, err := f.svc.Store.SaveTx(f.ctx, f.uid, 0, TxInput{Kind: kind, AccountID: f.accs[acc].ID, CategoryID: f.cats[cat], Amount: amount, OccurredOn: date, Note: note})
	if err != nil || !ok {
		f.t.Fatalf("add: %v %v", ok, err)
	}
	return id
}

func month(y int, m time.Month) time.Time { return time.Date(y, m, 1, 0, 0, 0, 0, dush) }

// Демо-месяц из макета: итог 6 380 сом.
func (f *fx) november() {
	const card, cash = 0, 1
	f.add(Expense, "Большие покупки", card, 55000, "2026-11-09", "Кроссовки себе")
	f.add(Expense, "Большие покупки", cash, 90000, "2026-11-17", "Подарок сестре на день рождения")
	f.add(Expense, "Большие покупки", card, 65000, "2026-11-23", "Клавиатура себе\nМеханическая, взял вместо старой")
	f.add(Expense, "Еда", cash, 1000, "2026-11-24", "Лепёшка")
	f.add(Expense, "Транспорт", cash, 600, "2026-11-24", "Маршрутка")
	f.add(Expense, "Еда", cash, 5500, "2026-11-24", "Обед в столовой")
	f.add(Expense, "Связь", card, 1400, "2026-11-24", "Пополнение связи")
	f.add(Expense, "Жильё", card, 419500, "2026-11-01", "Квартира")
}

func TestMonthTotalsAndMatrix(t *testing.T) {
	f := setup(t)
	f.november()
	// Граничные даты: 31 октября и 1 декабря не входят в ноябрь.
	f.add(Expense, "Еда", 1, 99900, "2026-10-31", "")
	f.add(Expense, "Еда", 1, 88800, "2026-12-01", "")

	ts, total, err := f.svc.MonthTx(f.ctx, f.uid, Expense, month(2026, 11))
	if err != nil {
		t.Fatal(err)
	}
	if len(ts) != 8 || total.Get(money.TJS) != 638000 {
		t.Fatalf("ноябрь: %d операций, итог %s", len(ts), total.Format())
	}
	if ts[0].OccurredOn != "2026-11-24" || ts[len(ts)-1].OccurredOn != "2026-11-01" {
		t.Error("сортировка: новые сверху")
	}
	// Итог в заголовке = сумма строк.
	var rows int64
	for _, x := range ts {
		rows += x.Amount
	}
	if rows != total.Get(money.TJS) {
		t.Error("итог не совпадает с суммой строк")
	}
	cats, _ := f.svc.Store.Categories(f.ctx, f.uid, Expense)
	m := BuildMatrix(ts, cats, dush)
	if len(m.Rows) != 5 {
		t.Fatalf("дней с тратами %d, ожидалось 5", len(m.Rows))
	}
	if len(m.Categories) != 5 {
		t.Fatalf("категорий с тратами %d, ожидалось 5", len(m.Categories))
	}
	day24 := m.Rows[0]
	var food money.Multi
	for i, c := range m.Categories {
		if c.Name == "Еда" {
			food = day24.Cells[i]
		}
	}
	if food.Get(money.TJS) != 6500 || day24.Total.Get(money.TJS) != 8500 {
		t.Fatalf("24 ноября: еда %d, итог %d", food.Get(money.TJS), day24.Total.Get(money.TJS))
	}
	var sumCols int64
	for _, c := range m.Totals {
		sumCols += c.Get(money.TJS)
	}
	if sumCols != 638000 || m.Total.Get(money.TJS) != 638000 {
		t.Error("подвал матрицы не совпадает с итогом месяца")
	}
	// Пустой месяц.
	if ts, total, _ := f.svc.MonthTx(f.ctx, f.uid, Expense, month(2026, 9)); len(ts) != 0 || !total.IsZero() {
		t.Error("сентябрь должен быть пустым")
	}
	// Январь следующего года: переход через год.
	f.add(Expense, "Еда", 1, 100, "2027-01-31", "")
	if ts, _, _ := f.svc.MonthTx(f.ctx, f.uid, Expense, month(2027, 1)); len(ts) != 1 {
		t.Error("январь 2027")
	}
}

func TestBalancesCurrencies(t *testing.T) {
	f := setup(t)
	card, cash, usd := f.accs[0], f.accs[1], f.accs[2]
	f.svc.Store.SetOpeningBalance(f.ctx, f.uid, card.ID, 500000)
	f.svc.Store.SetOpeningBalance(f.ctx, f.uid, usd.ID, 30000)
	f.add(Income, "Зарплата", 0, 900000, "2026-11-05", "")
	f.add(Expense, "Еда", 0, 1400, "2026-11-24", "")
	f.add(Expense, "Еда", 1, 600, "2026-11-24", "")
	f.add(Income, "Подарок", 2, 2000, "2026-11-10", "")
	del := f.add(Expense, "Еда", 0, 100000, "2026-11-24", "удалю")
	f.svc.Store.DeleteTx(f.ctx, f.uid, del)

	bs, _ := f.svc.Balances(f.ctx, f.uid)
	want := map[int64]int64{card.ID: 500000 + 900000 - 1400, cash.ID: -600, usd.ID: 32000}
	for _, b := range bs {
		if b.Balance != want[b.ID] {
			t.Errorf("%s: %d, ожидалось %d", b.Name, b.Balance, want[b.ID])
		}
	}
	// Трата в долларах получает валюту счёта и не смешивается с сомони.
	f.add(Expense, "Еда", 2, 1500, "2026-11-24", "")
	_, total, _ := f.svc.MonthTx(f.ctx, f.uid, Expense, month(2026, 11))
	if total.Get(money.TJS) != 2000 || total.Get(money.USD) != 1500 {
		t.Fatalf("итог по валютам: %v", total)
	}
	if total.Format() != "20 сом. и 15 $" {
		t.Errorf("подпись итога: %q", total.Format())
	}
	if bs[2].Label() != "320 $" {
		t.Errorf("долларовая таблетка: %q", bs[2].Label())
	}
}

func TestSoftDeleteUndoAndEdit(t *testing.T) {
	f := setup(t)
	id := f.add(Expense, "Большие покупки", 0, 65000, "2026-11-23", "Клавиатура себе")
	if ok, _ := f.svc.Store.DeleteTx(f.ctx, f.uid, id); !ok {
		t.Fatal("удаление")
	}
	if _, total, _ := f.svc.MonthTx(f.ctx, f.uid, Expense, month(2026, 11)); !total.IsZero() {
		t.Fatal("удалённая трата учитывается в итогах")
	}
	if ok, _ := f.svc.Store.DeleteTx(f.ctx, f.uid, id); ok {
		t.Fatal("повторное удаление")
	}
	if ok, _ := f.svc.Store.RestoreTx(f.ctx, f.uid, id); !ok {
		t.Fatal("отмена удаления")
	}
	if _, total, _ := f.svc.MonthTx(f.ctx, f.uid, Expense, month(2026, 11)); total.Get(money.TJS) != 65000 {
		t.Fatal("после отмены сумма должна вернуться")
	}
	// Смена категории переносит запись.
	_, ok, _ := f.svc.Store.SaveTx(f.ctx, f.uid, id, TxInput{Kind: Expense, AccountID: f.accs[1].ID, CategoryID: f.cats["Развлечения"], Amount: 70000, OccurredOn: "2026-11-22", Note: "Игра"})
	if !ok {
		t.Fatal("правка")
	}
	got, _ := f.svc.Store.GetTx(f.ctx, f.uid, id)
	if got.CategoryName != "Развлечения" || got.AccountName != "Наличные" || got.Amount != 70000 || got.Title() != "Игра" {
		t.Fatalf("после правки: %+v", got)
	}
	// Нельзя сохранить трату в категорию доходов.
	if _, ok, _ := f.svc.Store.SaveTx(f.ctx, f.uid, 0, TxInput{Kind: Expense, AccountID: f.accs[0].ID, CategoryID: f.cats["Зарплата"], Amount: 1, OccurredOn: "2026-11-01"}); ok {
		t.Fatal("трата в категории доходов")
	}
}

func TestBudget(t *testing.T) {
	tests := []struct {
		limit, spent int64
		pct          int64
		exhausted    bool
	}{{250000, 210000, 84, false}, {250000, 250000, 100, true}, {250000, 300000, 100, true}, {0, 5000, 0, false}}
	for _, tt := range tests {
		c := Category{}
		if tt.limit > 0 {
			c.MonthlyBudget = sql.NullInt64{Int64: tt.limit, Valid: true}
		}
		b := CategoryBudget(c, []Tx{{Amount: tt.spent, Currency: money.TJS}})
		if b.Pct() != tt.pct || b.Exhausted() != tt.exhausted {
			t.Errorf("бюджет %d/%d: %d%% %v", tt.spent, tt.limit, b.Pct(), b.Exhausted())
		}
	}
	f := setup(t)
	v := int64(250000)
	f.svc.Store.SetBudget(f.ctx, f.uid, f.cats["Большие покупки"], &v)
	f.november()
	bs, _ := f.svc.MonthBudgets(f.ctx, f.uid, month(2026, 11))
	if len(bs) != 1 || bs[0].Budget.Spent != 210000 || bs[0].Budget.Pct() != 84 {
		t.Fatalf("бюджеты месяца: %+v", bs)
	}
}

func TestTimezoneDayBoundary(t *testing.T) {
	// 30 ноября 20:00 UTC — в Душанбе (UTC+5) уже 1 декабря.
	now := time.Date(2026, 11, 30, 20, 0, 0, 0, time.UTC)
	svc := &Service{Loc: dush, Now: func() time.Time { return now }}
	if got := svc.today().Format("2006-01-02"); got != "2026-12-01" {
		t.Fatalf("сегодня в Душанбе: %s", got)
	}
	// А 30 ноября 18:59 UTC — ещё 30 ноября.
	now = time.Date(2026, 11, 30, 18, 59, 0, 0, time.UTC)
	if got := svc.today().Format("2006-01-02"); got != "2026-11-30" {
		t.Fatalf("сегодня в Душанбе: %s", got)
	}
	from, to := MonthRange(time.Date(2026, 12, 15, 0, 0, 0, 0, dush))
	if from != "2026-12-01" || to != "2027-01-01" {
		t.Fatalf("границы декабря: %s..%s", from, to)
	}
}

func TestIsolation(t *testing.T) {
	f := setup(t)
	a := f.uid
	idA := f.add(Expense, "Еда", 0, 5000, "2026-11-24", "секрет")
	aAcc, aCat := f.accs[0].ID, f.cats["Еда"]
	b := f.user("b")
	st := f.svc.Store
	if got, _ := st.GetTx(f.ctx, b, idA); got != nil {
		t.Fatal("Б видит трату А")
	}
	if ts, _ := st.ListTx(f.ctx, b, TxFilter{Kind: Expense, From: "2000-01-01", To: "3000-01-01"}); len(ts) != 0 {
		t.Fatal("Б видит траты А в списке")
	}
	if ok, _ := st.DeleteTx(f.ctx, b, idA); ok {
		t.Fatal("Б удалил трату А")
	}
	if _, ok, _ := st.SaveTx(f.ctx, b, idA, TxInput{Kind: Expense, AccountID: f.accs[0].ID, CategoryID: f.cats["Еда"], Amount: 1, OccurredOn: "2026-11-01"}); ok {
		t.Fatal("Б изменил трату А")
	}
	// Б не может записать трату на счёт или в категорию А.
	if _, ok, _ := st.SaveTx(f.ctx, b, 0, TxInput{Kind: Expense, AccountID: aAcc, CategoryID: f.cats["Еда"], Amount: 1, OccurredOn: "2026-11-01"}); ok {
		t.Fatal("Б записал трату на счёт А")
	}
	if _, ok, _ := st.SaveTx(f.ctx, b, 0, TxInput{Kind: Expense, AccountID: f.accs[0].ID, CategoryID: aCat, Amount: 1, OccurredOn: "2026-11-01"}); ok {
		t.Fatal("Б записал трату в категорию А")
	}
	if ok, _ := st.SetOpeningBalance(f.ctx, b, aAcc, 1); ok {
		t.Fatal("Б изменил счёт А")
	}
	if ok, _ := st.SetBudget(f.ctx, b, aCat, nil); ok {
		t.Fatal("Б изменил бюджет А")
	}
	got, _ := st.GetTx(f.ctx, a, idA)
	if got == nil || got.Amount != 5000 {
		t.Fatal("трата А изменилась")
	}
}
