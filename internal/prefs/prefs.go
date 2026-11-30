// Package prefs — настройки пользователя: какие разделы скрыты.
package prefs

import (
	"context"
	"database/sql"

	"diary/internal/db"
)

// Section — раздел, который можно скрыть.
type Section struct {
	Key, Name, Hint string
}

// Sections — разделы, которые пользователь может убрать, если ими не пользуется.
var Sections = []Section{
	{"deposits", "Депозиты", "Блок на странице «Доходы»"},
	{"loans", "Кредиты", "Пункт в меню «Финансы»"},
	{"debts", "Долги", "Пункт в меню «Финансы», долги на карточке контакта, в «Быстро добавить» и в «Итогах месяца»"},
	{"workouts", "Тренировки", "Пункт меню, «Быстро добавить», строки на «Сегодня» и в «Итогах месяца»"},
}

// Valid — есть ли такой раздел.
func Valid(key string) bool {
	for _, s := range Sections {
		if s.Key == key {
			return true
		}
	}
	return false
}

// Store — SQL-доступ к настройкам.
type Store struct{ DB *sql.DB }

// Hidden — множество скрытых разделов пользователя.
func (s *Store) Hidden(ctx context.Context, uid int64) (map[string]bool, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT substr(key, 6) FROM user_prefs WHERE user_id = ? AND key LIKE 'hide:%' AND value = '1'`, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	m := map[string]bool{}
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			return nil, err
		}
		m[k] = true
	}
	return m, rows.Err()
}

// SetHidden скрывает или возвращает раздел. Данные раздела не трогаются.
func (s *Store) SetHidden(ctx context.Context, uid int64, key string, hidden bool) error {
	v := "0"
	if hidden {
		v = "1"
	}
	_, err := s.DB.ExecContext(ctx, `INSERT INTO user_prefs(user_id, key, value, created_at) VALUES(?, ?, ?, ?)
		ON CONFLICT(user_id, key) DO UPDATE SET value = excluded.value`, uid, "hide:"+key, v, db.Now())
	return err
}
