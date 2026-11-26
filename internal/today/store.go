// Package today — экран «Сегодня» и самочувствие. Данные берутся из модулей финансов, здоровья и контактов.
package today

import (
	"context"
	"database/sql"

	"diary/internal/db"
)

// Store — самочувствие (mood_logs).
type Store struct{ DB *sql.DB }

// SetMood сохраняет оценку за день; повторный выбор меняет оценку (одна запись в день).
func (s *Store) SetMood(ctx context.Context, uid int64, day string, score int) error {
	_, err := s.DB.ExecContext(ctx, `INSERT INTO mood_logs(user_id, day, score, created_at) VALUES(?, ?, ?, ?)
		ON CONFLICT(user_id, day) DO UPDATE SET score = excluded.score`, uid, day, score, db.Now())
	return err
}

// Mood — оценка за день (0 — не выбрана).
func (s *Store) Mood(ctx context.Context, uid int64, day string) (int, error) {
	var v int
	err := s.DB.QueryRowContext(ctx, `SELECT score FROM mood_logs WHERE user_id = ? AND day = ?`, uid, day).Scan(&v)
	if err == sql.ErrNoRows {
		return 0, nil
	}
	return v, err
}

// MoodAvg — среднее самочувствие за [from, to) в десятых (39 = 3,9); ok=false, если оценок нет.
func (s *Store) MoodAvg(ctx context.Context, uid int64, from, to string) (int64, bool, error) {
	var sum, n int64
	err := s.DB.QueryRowContext(ctx, `SELECT COALESCE(SUM(score), 0), COUNT(*) FROM mood_logs WHERE user_id = ? AND day >= ? AND day < ?`, uid, from, to).Scan(&sum, &n)
	if err != nil || n == 0 {
		return 0, false, err
	}
	return (sum*10*2 + n) / (2 * n), true, nil // округление до десятых
}
