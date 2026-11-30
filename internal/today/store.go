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
		ON CONFLICT(user_id, day) DO UPDATE SET score = excluded.score, deleted_at = NULL`, uid, day, score, db.Now())
	return err
}

// Mood — оценка за день (0 — не выбрана).
func (s *Store) Mood(ctx context.Context, uid int64, day string) (int, error) {
	var v int
	err := s.DB.QueryRowContext(ctx, `SELECT score FROM mood_logs WHERE user_id = ? AND day = ? AND deleted_at IS NULL`, uid, day).Scan(&v)
	if err == sql.ErrNoRows {
		return 0, nil
	}
	return v, err
}

// MoodAvg — среднее самочувствие за [from, to) в десятых (39 = 3,9); ok=false, если оценок нет.
func (s *Store) MoodAvg(ctx context.Context, uid int64, from, to string) (int64, bool, error) {
	var sum, n int64
	err := s.DB.QueryRowContext(ctx, `SELECT COALESCE(SUM(score), 0), COUNT(*) FROM mood_logs WHERE user_id = ? AND deleted_at IS NULL AND day >= ? AND day < ?`, uid, from, to).Scan(&sum, &n)
	if err != nil || n == 0 {
		return 0, false, err
	}
	return (sum*10*2 + n) / (2 * n), true, nil // округление до десятых
}

// ClearMood снимает оценку за день (мягко, можно вернуть).
func (s *Store) ClearMood(ctx context.Context, uid int64, day string) (int64, error) {
	var id int64
	err := s.DB.QueryRowContext(ctx, `SELECT id FROM mood_logs WHERE user_id = ? AND day = ? AND deleted_at IS NULL`, uid, day).Scan(&id)
	if err == sql.ErrNoRows {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	_, err = db.SoftDelete(ctx, s.DB, "mood_logs", uid, id)
	return id, err
}

// MoodEntry — оценка за день.
type MoodEntry struct {
	ID    int64
	Day   string
	Score int
}

// Moods — оценки за [from, to), новые сверху.
func (s *Store) Moods(ctx context.Context, uid int64, from, to string) ([]MoodEntry, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, day, score FROM mood_logs WHERE user_id = ? AND deleted_at IS NULL AND day >= ? AND day < ? ORDER BY day DESC`, uid, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MoodEntry
	for rows.Next() {
		var m MoodEntry
		if err := rows.Scan(&m.ID, &m.Day, &m.Score); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func init() { db.RegisterSoftDelete("mood_logs") }
