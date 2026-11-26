package app

import (
	"context"
	"testing"

	"diary/internal/finance"
)

// Данные одного пользователя никогда не доступны другому.
func TestIsolationAccountsCategories(t *testing.T) {
	ta := newTestApp(t)
	ctx := context.Background()
	_, a := ta.signup(t, "Аня")
	_, b := ta.signup(t, "Боря")
	st := &finance.Store{DB: ta.DB}

	accA, _ := st.Accounts(ctx, a)
	accB, _ := st.Accounts(ctx, b)
	if len(accA) != 3 || len(accB) != 3 {
		t.Fatalf("у каждого должно быть 3 счёта: %d, %d", len(accA), len(accB))
	}
	for _, x := range accA {
		for _, y := range accB {
			if x.ID == y.ID {
				t.Fatal("счета пользователей пересекаются")
			}
		}
		if got, _ := st.Account(ctx, b, x.ID); got != nil {
			t.Fatal("пользователь Б видит счёт пользователя А")
		}
	}
	catA, _ := st.Categories(ctx, a, "expense")
	if len(catA) != len(finance.DefaultExpenseCategories) {
		t.Fatalf("категорий расходов %d", len(catA))
	}
	if got, _ := st.Category(ctx, b, catA[0].ID); got != nil {
		t.Fatal("пользователь Б видит категорию пользователя А")
	}
}
