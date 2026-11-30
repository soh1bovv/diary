// Package health — шаги, вес, питание, избранная еда и профиль тела.
package health

import (
	"context"
	"database/sql"

	"diary/internal/db"
)

func init() {
	db.RegisterSoftDelete("food_entries")
	db.RegisterSoftDelete("favorite_foods")
	db.RegisterSoftDelete("weight_logs")
	db.RegisterSoftDelete("step_logs")
}

// Store — SQL-доступ к здоровью. Все запросы фильтруются по user_id.
type Store struct{ DB *sql.DB }

// DayValue — значение за день.
type DayValue struct {
	Day   string
	Value int64
}

func scanDayValues(rows *sql.Rows, err error) ([]DayValue, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DayValue
	for rows.Next() {
		var v DayValue
		if err := rows.Scan(&v.Day, &v.Value); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// Weights — вес по дням за [from, to), граммы.
func (s *Store) Weights(ctx context.Context, uid int64, from, to string) ([]DayValue, error) {
	return scanDayValues(s.DB.QueryContext(ctx, `SELECT measured_on, grams FROM weight_logs WHERE user_id = ? AND deleted_at IS NULL AND measured_on >= ? AND measured_on < ? ORDER BY measured_on`, uid, from, to))
}

// LastWeight — последний вес не позже дня to (включительно); 0, если записей нет.
func (s *Store) LastWeight(ctx context.Context, uid int64, upTo string) (int64, error) {
	var g int64
	err := s.DB.QueryRowContext(ctx, `SELECT grams FROM weight_logs WHERE user_id = ? AND deleted_at IS NULL AND measured_on <= ? ORDER BY measured_on DESC LIMIT 1`, uid, upTo).Scan(&g)
	if err == sql.ErrNoRows {
		return 0, nil
	}
	return g, err
}

// SetWeight записывает вес за день (повторная запись за тот же день заменяет прежнюю).
func (s *Store) SetWeight(ctx context.Context, uid int64, day string, grams int64) error {
	_, err := s.DB.ExecContext(ctx, `INSERT INTO weight_logs(user_id, measured_on, grams, created_at) VALUES(?, ?, ?, ?)
		ON CONFLICT(user_id, measured_on) DO UPDATE SET grams = excluded.grams, deleted_at = NULL`, uid, day, grams, db.Now())
	return err
}

// Steps — шаги по дням за [from, to).
func (s *Store) Steps(ctx context.Context, uid int64, from, to string) ([]DayValue, error) {
	return scanDayValues(s.DB.QueryContext(ctx, `SELECT logged_on, steps FROM step_logs WHERE user_id = ? AND deleted_at IS NULL AND logged_on >= ? AND logged_on < ? ORDER BY logged_on`, uid, from, to))
}

// SetSteps записывает шаги за день (заменяет прежнее значение).
func (s *Store) SetSteps(ctx context.Context, uid int64, day string, steps int64) error {
	_, err := s.DB.ExecContext(ctx, `INSERT INTO step_logs(user_id, logged_on, steps, created_at) VALUES(?, ?, ?, ?)
		ON CONFLICT(user_id, logged_on) DO UPDATE SET steps = excluded.steps, deleted_at = NULL`, uid, day, steps, db.Now())
	return err
}

// Food — запись о еде.
type Food struct {
	ID       int64
	EatenOn  string
	Meal     string
	Dish     string
	Kcal     int64
	ProteinG int64
}

// FoodDay — еда за день по порядку добавления.
func (s *Store) FoodDay(ctx context.Context, uid int64, day string) ([]Food, error) {
	return s.foods(ctx, `SELECT id, eaten_on, meal, dish, kcal, protein_g FROM food_entries WHERE user_id = ? AND eaten_on = ? AND deleted_at IS NULL ORDER BY
		CASE meal WHEN 'breakfast' THEN 0 WHEN 'lunch' THEN 1 WHEN 'snack' THEN 2 ELSE 3 END, id`, uid, day)
}

func (s *Store) foods(ctx context.Context, q string, args ...any) ([]Food, error) {
	rows, err := s.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Food
	for rows.Next() {
		var f Food
		if err := rows.Scan(&f.ID, &f.EatenOn, &f.Meal, &f.Dish, &f.Kcal, &f.ProteinG); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// FoodTotals — сумма ккал и белка по дням за [from, to).
func (s *Store) FoodTotals(ctx context.Context, uid int64, from, to string) (map[string][2]int64, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT eaten_on, SUM(kcal), SUM(protein_g) FROM food_entries
		WHERE user_id = ? AND deleted_at IS NULL AND eaten_on >= ? AND eaten_on < ? GROUP BY eaten_on`, uid, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	m := map[string][2]int64{}
	for rows.Next() {
		var d string
		var k, p int64
		if err := rows.Scan(&d, &k, &p); err != nil {
			return nil, err
		}
		m[d] = [2]int64{k, p}
	}
	return m, rows.Err()
}

// AddFood добавляет запись о еде.
func (s *Store) AddFood(ctx context.Context, uid int64, f Food) (int64, error) {
	res, err := s.DB.ExecContext(ctx, `INSERT INTO food_entries(user_id, eaten_on, meal, dish, kcal, protein_g, created_at) VALUES(?,?,?,?,?,?,?)`,
		uid, f.EatenOn, f.Meal, f.Dish, f.Kcal, f.ProteinG, db.Now())
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// UpdateFood меняет запись о еде.
func (s *Store) UpdateFood(ctx context.Context, uid, id int64, f Food) (bool, error) {
	res, err := s.DB.ExecContext(ctx, `UPDATE food_entries SET eaten_on=?, meal=?, dish=?, kcal=?, protein_g=? WHERE id=? AND user_id=? AND deleted_at IS NULL`,
		f.EatenOn, f.Meal, f.Dish, f.Kcal, f.ProteinG, id, uid)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n == 1, nil
}

// GetFood — одна запись.
func (s *Store) GetFood(ctx context.Context, uid, id int64) (*Food, error) {
	fs, err := s.foods(ctx, `SELECT id, eaten_on, meal, dish, kcal, protein_g FROM food_entries WHERE user_id = ? AND id = ? AND deleted_at IS NULL`, uid, id)
	if err != nil || len(fs) == 0 {
		return nil, err
	}
	return &fs[0], nil
}

// CopyDay копирует еду одного дня на другой (кнопка «Повторить вчерашнее»). Возвращает число записей.
func (s *Store) CopyDay(ctx context.Context, uid int64, from, to string) (int64, error) {
	res, err := s.DB.ExecContext(ctx, `INSERT INTO food_entries(user_id, eaten_on, meal, dish, kcal, protein_g, created_at)
		SELECT user_id, ?, meal, dish, kcal, protein_g, ? FROM food_entries WHERE user_id = ? AND eaten_on = ? AND deleted_at IS NULL ORDER BY id`, to, db.Now(), uid, from)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// Favorite — избранная еда для быстрого добавления.
type Favorite struct {
	ID       int64
	Name     string
	Kcal     int64
	ProteinG int64
}

// Favorites — избранное пользователя.
func (s *Store) Favorites(ctx context.Context, uid int64) ([]Favorite, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, name, kcal, protein_g FROM favorite_foods WHERE user_id = ? AND deleted_at IS NULL ORDER BY id`, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Favorite
	for rows.Next() {
		var f Favorite
		if err := rows.Scan(&f.ID, &f.Name, &f.Kcal, &f.ProteinG); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// Favorite — одна запись избранного.
func (s *Store) Favorite(ctx context.Context, uid, id int64) (*Favorite, error) {
	var f Favorite
	err := s.DB.QueryRowContext(ctx, `SELECT id, name, kcal, protein_g FROM favorite_foods WHERE user_id = ? AND id = ? AND deleted_at IS NULL`, uid, id).Scan(&f.ID, &f.Name, &f.Kcal, &f.ProteinG)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return &f, err
}

// AddFavorite добавляет блюдо в избранное (если такого названия ещё нет).
func (s *Store) AddFavorite(ctx context.Context, uid int64, name string, kcal, protein int64) error {
	_, err := s.DB.ExecContext(ctx, `INSERT INTO favorite_foods(user_id, name, kcal, protein_g, created_at)
		SELECT ?, ?, ?, ?, ? WHERE NOT EXISTS (SELECT 1 FROM favorite_foods WHERE user_id = ? AND name = ? AND deleted_at IS NULL)`,
		uid, name, kcal, protein, db.Now(), uid, name)
	return err
}

// Profile — профиль тела.
type Profile struct {
	HeightCM  int64
	BirthYear int64
	Sex       string
	Activity  int64 // × 1000
	FatTenths int64 // × 10
	Exists    bool
}

// Profile — профиль пользователя (пустой, если не заполнен).
func (s *Store) Profile(ctx context.Context, uid int64) (Profile, error) {
	var p Profile
	err := s.DB.QueryRowContext(ctx, `SELECT height_cm, birth_year, sex, activity, fat_tenths FROM body_profile WHERE user_id = ?`, uid).
		Scan(&p.HeightCM, &p.BirthYear, &p.Sex, &p.Activity, &p.FatTenths)
	if err == sql.ErrNoRows {
		return p, nil
	}
	p.Exists = err == nil
	return p, err
}

// SaveProfile сохраняет профиль.
func (s *Store) SaveProfile(ctx context.Context, uid int64, p Profile) error {
	_, err := s.DB.ExecContext(ctx, `INSERT INTO body_profile(user_id, height_cm, birth_year, sex, activity, fat_tenths, created_at, updated_at) VALUES(?,?,?,?,?,?,?,?)
		ON CONFLICT(user_id) DO UPDATE SET height_cm=excluded.height_cm, birth_year=excluded.birth_year, sex=excluded.sex, activity=excluded.activity,
		fat_tenths=excluded.fat_tenths, updated_at=excluded.updated_at`, uid, p.HeightCM, p.BirthYear, p.Sex, p.Activity, p.FatTenths, db.Now(), db.Now())
	return err
}

// SoftDelete / Restore — еда и избранное.
func (s *Store) SoftDelete(ctx context.Context, table string, uid, id int64) (bool, error) {
	return db.SoftDelete(ctx, s.DB, table, uid, id)
}

// Restore снимает пометку удаления.
func (s *Store) Restore(ctx context.Context, table string, uid, id int64) (bool, error) {
	return db.Restore(ctx, s.DB, table, uid, id)
}

// LogEntry — запись о весе или шагах для списка правки.
type LogEntry struct {
	ID    int64
	Day   string
	Value int64
}

// Log — записи таблицы weight_logs или step_logs за [from, to), новые сверху.
func (s *Store) Log(ctx context.Context, uid int64, table, from, to string) ([]LogEntry, error) {
	col, val := "measured_on", "grams"
	if table == "step_logs" {
		col, val = "logged_on", "steps"
	} else if table != "weight_logs" {
		return nil, nil
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id, `+col+`, `+val+` FROM `+table+`
		WHERE user_id = ? AND deleted_at IS NULL AND `+col+` >= ? AND `+col+` < ? ORDER BY `+col+` DESC`, uid, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []LogEntry
	for rows.Next() {
		var e LogEntry
		if err := rows.Scan(&e.ID, &e.Day, &e.Value); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// LogGet — одна запись веса или шагов пользователя.
func (s *Store) LogGet(ctx context.Context, uid int64, table string, id int64) (*LogEntry, error) {
	col, val := "measured_on", "grams"
	if table == "step_logs" {
		col, val = "logged_on", "steps"
	} else if table != "weight_logs" {
		return nil, nil
	}
	var e LogEntry
	err := s.DB.QueryRowContext(ctx, `SELECT id, `+col+`, `+val+` FROM `+table+` WHERE user_id = ? AND id = ? AND deleted_at IS NULL`, uid, id).Scan(&e.ID, &e.Day, &e.Value)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return &e, err
}
