package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"time"

	"diary/internal/contacts"
	"diary/internal/finance"
	"diary/internal/health"
	"diary/internal/money"
)

// Демо-пользователь для разработки (команда -seed). В рабочие данные не попадает.
const (
	DemoName     = "demo"
	DemoPassword = "demo-password"
)

// Seed создаёт пользователя demo и заполняет его данными из макета (ноябрь 2026, плюс октябрь для сравнений).
// Только для разработки: go run ./cmd/diary -seed.
func Seed(ctx context.Context, a *App) error {
	var exists int
	if err := a.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE name_key = ?`, DemoName).Scan(&exists); err != nil {
		return err
	}
	if exists > 0 {
		return errors.New("пользователь demo уже есть — демо-данные не перезаписываются")
	}
	u, err := a.Auth.CreateUser(ctx, DemoName, DemoPassword)
	if err != nil {
		return err
	}
	s := &seeder{ctx: ctx, a: a, uid: u.ID}
	s.run()
	if s.err != nil {
		return s.err
	}
	log.Printf("демо-данные готовы: вход %s / %s", DemoName, DemoPassword)
	return nil
}

type seeder struct {
	ctx  context.Context
	a    *App
	uid  int64
	err  error
	accs map[string]int64
	cats map[string]int64
	ppl  map[string]int64
}

func (s *seeder) check(err error) {
	if err != nil && s.err == nil {
		s.err = err
	}
}

func m(v int64) int64 { return v * 100 }

func (s *seeder) run() {
	fs := s.a.Finance.Store
	accs, err := fs.Accounts(s.ctx, s.uid)
	s.check(err)
	s.accs = map[string]int64{}
	for _, x := range accs {
		s.accs[x.Name] = x.ID
	}
	s.cats = map[string]int64{}
	for _, k := range []string{finance.Expense, finance.Income} {
		cs, err := fs.Categories(s.ctx, s.uid, k)
		s.check(err)
		for _, c := range cs {
			s.cats[c.Name] = c.ID
		}
	}
	// Счета: начальные остатки так, чтобы вышло «Карта 4 870», «Наличные 1 250», «320 $».
	_, err = fs.SetOpeningBalance(s.ctx, s.uid, s.accs["Карта"], m(4870-9000+14+650+550+4195-9135+4195+2740)) // учтены и октябрьские операции
	s.check(err)
	_, err = fs.SetOpeningBalance(s.ctx, s.uid, s.accs["Наличные"], m(1250-500+10+6+55+900))
	s.check(err)
	_, err = fs.SetOpeningBalance(s.ctx, s.uid, s.accs["Доллары"], m(320))
	s.check(err)
	budget := m(2500)
	_, err = fs.SetBudget(s.ctx, s.uid, s.cats["Большие покупки"], &budget)
	s.check(err)

	tx := func(kind, cat, acc string, amount int64, date, note string) {
		_, _, err := fs.SaveTx(s.ctx, s.uid, 0, finance.TxInput{Kind: kind, AccountID: s.accs[acc], CategoryID: s.cats[cat], Amount: amount, OccurredOn: date, Note: note})
		s.check(err)
	}
	// Ноябрь — как в макете: расходы 6 380, доходы 9 500.
	tx(finance.Expense, "Жильё", "Карта", m(4195), "2026-11-01", "Квартира")
	tx(finance.Expense, "Большие покупки", "Карта", m(550), "2026-11-09", "Кроссовки себе")
	tx(finance.Expense, "Большие покупки", "Наличные", m(900), "2026-11-17", "Подарок сестре на день рождения")
	tx(finance.Expense, "Большие покупки", "Карта", m(650), "2026-11-23", "Клавиатура себе\nМеханическая, взял вместо старой, у которой залипали клавиши.")
	tx(finance.Expense, "Еда", "Наличные", m(10), "2026-11-24", "Лепёшка")
	tx(finance.Expense, "Транспорт", "Наличные", m(6), "2026-11-24", "Маршрутка")
	tx(finance.Expense, "Еда", "Наличные", m(55), "2026-11-24", "Обед в столовой")
	tx(finance.Expense, "Связь", "Карта", m(14), "2026-11-24", "Пополнение связи")
	tx(finance.Income, "Зарплата", "Карта", m(9000), "2026-11-05", "Зарплата")
	tx(finance.Income, "Подработка", "Наличные", m(500), "2026-11-18", "Подработка")
	// Октябрь — для сравнения «к октябрю».
	tx(finance.Expense, "Жильё", "Карта", m(4195), "2026-10-01", "Квартира")
	tx(finance.Expense, "Еда", "Карта", m(2740), "2026-10-15", "Продукты за месяц")
	tx(finance.Income, "Зарплата", "Карта", m(9135), "2026-10-05", "Зарплата")

	_, err = fs.SaveDeposit(s.ctx, s.uid, 0, finance.Deposit{Bank: "Ориёнбонк", Amount: m(10000), Currency: money.TJS, RateBP: 1200, TermMonths: 12, OpenedOn: "2026-09-10"})
	s.check(err)
	_, err = fs.SaveDeposit(s.ctx, s.uid, 0, finance.Deposit{Bank: "Эсхата", Amount: m(500), Currency: money.USD, RateBP: 400, TermMonths: 6, OpenedOn: "2026-10-10"})
	s.check(err)
	for _, x := range []finance.Subscription{
		{Name: "Музыка", Amount: m(39), Period: "month", NextChargeOn: "2026-12-02", AccountID: s.accs["Карта"]},
		{Name: "Облако для фото", Amount: m(300), Period: "year", NextChargeOn: "2027-03-14", AccountID: s.accs["Карта"]},
		{Name: "Мобильная связь", Amount: m(60), Period: "month", NextChargeOn: "2026-12-01", AccountID: s.accs["Наличные"]},
	} {
		_, err := fs.SaveSubscription(s.ctx, s.uid, 0, x)
		s.check(err)
	}
	for _, l := range []struct {
		finance.Loan
		paid int64
	}{
		{finance.Loan{Name: "Потребительский кредит", Bank: "Ориёнбонк", InitialAmount: m(15000), MonthlyPayment: m(1000), PaymentDay: 15}, m(6000)},
		{finance.Loan{Name: "Кредит на ноутбук", Bank: "Амонатбонк", InitialAmount: m(5000), MonthlyPayment: m(400), PaymentDay: 15}, m(1800)},
		{finance.Loan{Name: "Рассрочка на телефон", Bank: "Алиф Банк", InitialAmount: m(3600), MonthlyPayment: m(300), PaymentDay: 5}, m(1800)},
	} {
		_, err := fs.SaveLoan(s.ctx, s.uid, 0, l.Loan, l.paid, "2026-11-01")
		s.check(err)
	}

	// Контакты.
	cs := s.a.Contacts
	tags, err := cs.Tags(s.ctx, s.uid)
	s.check(err)
	tag := map[string]int64{}
	for _, t := range tags {
		tag[t.Name] = t.ID
	}
	s.ppl = map[string]int64{}
	created := map[string]string{"Андрей": "2026-09-01", "Матвей": "2026-11-20", "Миша": "2026-10-03", "Фарход": "2026-10-03", "Мадина": "2026-08-15", "Рустам": "2026-11-12", "Дилшод": "2026-11-21"}
	for _, p := range []struct {
		name string
		in   contacts.Input
	}{
		{"Андрей", contacts.Input{Phone: "+992 90 111 22 33", Description: "Военный, друг", TagIDs: []int64{tag["Друзья"]}}},
		{"Матвей", contacts.Input{Phone: "+992 91 222 33 44", Description: "Адвокат", TagIDs: []int64{tag["Юрист"]}}},
		{"Миша", contacts.Input{Phone: "+992 92 333 44 55", Description: "Одноклассник, сидели за одной партой.", Occupation: "Работает в логистике.", HowMet: "Школа, 5 класс.", Birthday: "03-14", TagIDs: []int64{tag["Школа"], tag["Друзья"]}}},
		{"Фарход", contacts.Input{Phone: "+992 93 444 55 66", Description: "Однокурсник", TagIDs: []int64{tag["Вуз"]}}},
		{"Мадина", contacts.Input{Phone: "+992 98 555 66 77", Description: "Сестра", TagIDs: []int64{tag["Семья"]}}},
		{"Рустам", contacts.Input{Phone: "+992 90 666 77 88"}},
		{"Дилшод", contacts.Input{Phone: "+992 91 777 88 99"}},
	} {
		p.in.Name = p.name
		id, err := cs.Save(s.ctx, s.uid, 0, p.in)
		s.check(err)
		s.ppl[p.name] = id
		_, err = s.a.DB.ExecContext(s.ctx, `UPDATE contacts SET created_at = ? WHERE id = ?`, created[p.name]+"T08:00:00Z", id)
		s.check(err)
	}
	_, err = cs.Save(s.ctx, s.uid, s.ppl["Миша"], contacts.Input{Name: "Миша", Phone: "+992 92 333 44 55", Description: "Одноклассник, сидели за одной партой.", Occupation: "Работает в логистике.", HowMet: "Школа, 5 класс.", Birthday: "03-14",
		TagIDs: []int64{tag["Школа"], tag["Друзья"]}, NewLinkTo: s.ppl["Фарход"], NewLinkLabel: "одноклассник"})
	s.check(err)

	// Долги.
	debt := func(who, dir string, amount int64, cur, from, due string) {
		_, err := fs.SaveDebt(s.ctx, s.uid, 0, finance.Debt{ContactID: s.ppl[who], Direction: dir, Amount: amount, Currency: cur, BorrowedOn: from, DueOn: due})
		s.check(err)
	}
	debt("Миша", finance.TheyOweMe, m(500), money.TJS, "2026-11-12", "")
	debt("Фарход", finance.TheyOweMe, m(20), money.USD, "2026-11-15", "2026-12-10")
	debt("Рустам", finance.IOwe, m(300), money.TJS, "2026-11-20", "2026-11-30")
	ds, err := fs.Debts(s.ctx, s.uid, s.ppl["Миша"])
	s.check(err)
	if len(ds) > 0 {
		_, err = fs.AddRepayment(s.ctx, s.uid, ds[0].ID, m(200), "2026-11-21", sql.NullInt64{})
		s.check(err)
	}

	// Здоровье.
	hs := s.a.Health.Store
	s.check(hs.SaveProfile(s.ctx, s.uid, health.Profile{HeightCM: 178, FatTenths: 180, Activity: 1550}))
	start := time.Date(2026, 10, 25, 0, 0, 0, 0, time.UTC)
	weights := []int64{780, 781, 779, 777, 778, 776, 777, 775, 774, 776, 775, 773, 774, 772, 771, 773, 772, 770, 769, 770, 768, 769, 767, 766, 767, 765, 766, 764, 765, 764, 764}
	for i, w := range weights {
		s.check(hs.SetWeight(s.ctx, s.uid, start.AddDate(0, 0, i).Format("2006-01-02"), w*100))
	}
	day := func(d int) string { return fmt.Sprintf("2026-11-%02d", d) }
	for d := 1; d <= 24; d++ {
		steps := int64(6200 + (d*731)%2600)
		if d == 24 {
			steps = 6840
		}
		s.check(hs.SetSteps(s.ctx, s.uid, day(d), steps))
		if d < 24 {
			_, err := hs.AddFood(s.ctx, s.uid, health.Food{EatenOn: day(d), Meal: "lunch", Dish: "Обед и ужин", Kcal: int64(2240 + (d*137)%200), ProteinG: 75})
			s.check(err)
		}
	}
	for d := 1; d <= 31; d++ {
		s.check(hs.SetSteps(s.ctx, s.uid, fmt.Sprintf("2026-10-%02d", d), 6700))
	}
	for _, f := range []health.Food{
		{Meal: "breakfast", Dish: "Овсянка с бананом", Kcal: 420, ProteinG: 14},
		{Meal: "lunch", Dish: "Плов", Kcal: 780, ProteinG: 32},
		{Meal: "snack", Dish: "Творог", Kcal: 180, ProteinG: 28},
	} {
		f.EatenOn = day(24)
		_, err := hs.AddFood(s.ctx, s.uid, f)
		s.check(err)
	}
	for _, f := range []struct {
		n    string
		k, p int64
	}{{"Кофе с молоком", 80, 3}, {"Яйца, 2 шт", 150, 12}, {"Банан", 105, 1}} {
		s.check(hs.AddFavorite(s.ctx, s.uid, f.n, f.k, f.p))
	}
	// Самочувствие: ноябрь в среднем 3,9, октябрь — 3,6.
	for d := 1; d <= 24; d++ {
		score := 4
		if d%10 == 3 {
			score = 3
		}
		s.check(s.a.Today.Store.SetMood(s.ctx, s.uid, day(d), score))
	}
	for d := 1; d <= 10; d++ {
		score := 4
		if d <= 4 {
			score = 3
		}
		s.check(s.a.Today.Store.SetMood(s.ctx, s.uid, fmt.Sprintf("2026-10-%02d", d), score))
	}
}
