package finance

import (
	"context"
	"database/sql"

	"diary/internal/db"
)

// Счета и категории, которые получает каждый новый пользователь.
var (
	defaultAccounts = []struct{ Name, Currency, Kind string }{
		{"Карта", "TJS", "card"},
		{"Наличные", "TJS", "cash"},
		{"Доллары", "USD", "usd"},
	}
	DefaultExpenseCategories = []string{"Еда", "Транспорт", "Жильё", "Связь", "Большие покупки", "Развлечения", "Прочее"}
	DefaultIncomeCategories  = []string{"Зарплата", "Подработка", "Подарок"}
)

// InitUser заводит счета и категории нового пользователя (вызывается в транзакции создания).
func InitUser(ctx context.Context, tx *sql.Tx, userID int64) error {
	now := db.Now()
	for i, a := range defaultAccounts {
		if _, err := tx.ExecContext(ctx, `INSERT INTO accounts(user_id, name, currency, kind, opening_balance, sort, created_at) VALUES(?, ?, ?, ?, 0, ?, ?)`,
			userID, a.Name, a.Currency, a.Kind, i, now); err != nil {
			return err
		}
	}
	for i, n := range DefaultExpenseCategories {
		if _, err := tx.ExecContext(ctx, `INSERT INTO categories(user_id, name, kind, sort, created_at) VALUES(?, ?, 'expense', ?, ?)`, userID, n, i, now); err != nil {
			return err
		}
	}
	for i, n := range DefaultIncomeCategories {
		if _, err := tx.ExecContext(ctx, `INSERT INTO categories(user_id, name, kind, sort, created_at) VALUES(?, ?, 'income', ?, ?)`, userID, n, i, now); err != nil {
			return err
		}
	}
	return nil
}
