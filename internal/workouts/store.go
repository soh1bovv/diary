// Package workouts — тренировки: силовые (упражнения, подходы, повторы, вес) и кардио.
package workouts

import (
	"context"
	"database/sql"
	"strings"

	"diary/internal/db"
)

func init() {
	for _, t := range []string{"workouts", "workout_sets", "workout_cardio"} {
		db.RegisterSoftDelete(t)
	}
}

// DefaultExercises — упражнения нового пользователя.
var DefaultExercises = []string{"Жим лёжа", "Приседания", "Становая тяга", "Жим стоя", "Тяга в наклоне", "Подтягивания", "Отжимания", "Выпады"}

// InitUser заводит справочник упражнений нового пользователя.
func InitUser(ctx context.Context, tx *sql.Tx, uid int64) error {
	for _, n := range DefaultExercises {
		if _, err := tx.ExecContext(ctx, `INSERT INTO exercises(user_id, name, created_at) VALUES(?, ?, ?)`, uid, n, db.Now()); err != nil {
			return err
		}
	}
	return nil
}

// Store — SQL-доступ к тренировкам. Все запросы фильтруются по user_id.
type Store struct{ DB *sql.DB }

// Exercise — упражнение из справочника.
type Exercise struct {
	ID   int64
	Name string
}

// Exercises — упражнения пользователя по алфавиту.
func (s *Store) Exercises(ctx context.Context, uid int64) ([]Exercise, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, name FROM exercises WHERE user_id = ? AND archived_at IS NULL ORDER BY name COLLATE NOCASE, id`, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Exercise
	for rows.Next() {
		var e Exercise
		if err := rows.Scan(&e.ID, &e.Name); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// Exercise — одно упражнение пользователя.
func (s *Store) Exercise(ctx context.Context, uid, id int64) (*Exercise, error) {
	var e Exercise
	err := s.DB.QueryRowContext(ctx, `SELECT id, name FROM exercises WHERE user_id = ? AND id = ?`, uid, id).Scan(&e.ID, &e.Name)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return &e, err
}

// EnsureExercise возвращает id упражнения с таким названием (без учёта регистра), создавая его при необходимости.
func (s *Store) EnsureExercise(ctx context.Context, uid int64, name string) (int64, error) {
	all, err := s.Exercises(ctx, uid)
	if err != nil {
		return 0, err
	}
	key := strings.ToLower(strings.TrimSpace(name))
	for _, e := range all {
		if strings.ToLower(e.Name) == key {
			return e.ID, nil
		}
	}
	res, err := s.DB.ExecContext(ctx, `INSERT INTO exercises(user_id, name, created_at) VALUES(?, ?, ?)`, uid, strings.TrimSpace(name), db.Now())
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// Set — подход: повторы × вес (граммы; 0 — свой вес).
type Set struct {
	ID         int64
	WorkoutID  int64
	ExerciseID int64
	Exercise   string
	Reps       int64
	WeightG    int64
	DoneOn     string
}

// Cardio — кардио: вид, время, дистанция (метры), калории.
type Cardio struct {
	ID          int64
	WorkoutID   int64
	Kind        string
	DurationMin int64
	DistanceM   int64
	Kcal        int64
}

// Workout — тренировка со всеми подходами и кардио.
type Workout struct {
	ID          int64
	DoneOn      string
	Title       string
	DurationMin int64
	Note        string
	Sets        []Set
	Cardio      []Cardio
}

// List — тренировки за [from, to) с подходами и кардио, новые сверху.
func (s *Store) List(ctx context.Context, uid int64, from, to string) ([]*Workout, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, done_on, title, duration_min, note FROM workouts
		WHERE user_id = ? AND deleted_at IS NULL AND done_on >= ? AND done_on < ? ORDER BY done_on DESC, id DESC`, uid, from, to)
	if err != nil {
		return nil, err
	}
	var out []*Workout
	byID := map[int64]*Workout{}
	for rows.Next() {
		w := &Workout{}
		if err := rows.Scan(&w.ID, &w.DoneOn, &w.Title, &w.DurationMin, &w.Note); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, w)
		byID[w.ID] = w
	}
	rows.Close()
	if err := rows.Err(); err != nil || len(out) == 0 {
		return out, err
	}
	sets, err := s.sets(ctx, `w.user_id = ? AND w.done_on >= ? AND w.done_on < ?`, uid, from, to)
	if err != nil {
		return nil, err
	}
	for _, st := range sets {
		if w := byID[st.WorkoutID]; w != nil {
			w.Sets = append(w.Sets, st)
		}
	}
	cs, err := s.cardio(ctx, `w.user_id = ? AND w.done_on >= ? AND w.done_on < ?`, uid, from, to)
	if err != nil {
		return nil, err
	}
	for _, c := range cs {
		if w := byID[c.WorkoutID]; w != nil {
			w.Cardio = append(w.Cardio, c)
		}
	}
	return out, nil
}

func (s *Store) sets(ctx context.Context, where string, args ...any) ([]Set, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT st.id, st.workout_id, st.exercise_id, e.name, st.reps, st.weight_g, w.done_on
		FROM workout_sets st JOIN workouts w ON w.id = st.workout_id JOIN exercises e ON e.id = st.exercise_id
		WHERE st.deleted_at IS NULL AND w.deleted_at IS NULL AND st.user_id = w.user_id AND `+where+` ORDER BY w.done_on, st.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Set
	for rows.Next() {
		var x Set
		if err := rows.Scan(&x.ID, &x.WorkoutID, &x.ExerciseID, &x.Exercise, &x.Reps, &x.WeightG, &x.DoneOn); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Store) cardio(ctx context.Context, where string, args ...any) ([]Cardio, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT c.id, c.workout_id, c.kind, c.duration_min, c.distance_m, c.kcal
		FROM workout_cardio c JOIN workouts w ON w.id = c.workout_id
		WHERE c.deleted_at IS NULL AND w.deleted_at IS NULL AND c.user_id = w.user_id AND `+where+` ORDER BY c.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Cardio
	for rows.Next() {
		var x Cardio
		if err := rows.Scan(&x.ID, &x.WorkoutID, &x.Kind, &x.DurationMin, &x.DistanceM, &x.Kcal); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// Get — тренировка пользователя с подходами и кардио; nil, если нет или удалена.
func (s *Store) Get(ctx context.Context, uid, id int64) (*Workout, error) {
	w := &Workout{}
	err := s.DB.QueryRowContext(ctx, `SELECT id, done_on, title, duration_min, note FROM workouts WHERE user_id = ? AND id = ? AND deleted_at IS NULL`, uid, id).
		Scan(&w.ID, &w.DoneOn, &w.Title, &w.DurationMin, &w.Note)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if w.Sets, err = s.sets(ctx, `w.user_id = ? AND w.id = ?`, uid, id); err != nil {
		return nil, err
	}
	w.Cardio, err = s.cardio(ctx, `w.user_id = ? AND w.id = ?`, uid, id)
	return w, err
}

// Save создаёт (id == 0) или обновляет тренировку. Возвращает id.
func (s *Store) Save(ctx context.Context, uid, id int64, w Workout) (int64, bool, error) {
	if id == 0 {
		res, err := s.DB.ExecContext(ctx, `INSERT INTO workouts(user_id, done_on, title, duration_min, note, created_at) VALUES(?,?,?,?,?,?)`,
			uid, w.DoneOn, w.Title, w.DurationMin, w.Note, db.Now())
		if err != nil {
			return 0, false, err
		}
		nid, _ := res.LastInsertId()
		return nid, true, nil
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE workouts SET done_on=?, title=?, duration_min=?, note=? WHERE id=? AND user_id=? AND deleted_at IS NULL`,
		w.DoneOn, w.Title, w.DurationMin, w.Note, id, uid)
	if err != nil {
		return 0, false, err
	}
	n, _ := res.RowsAffected()
	return id, n == 1, nil
}

// AddSets добавляет n одинаковых подходов упражнения в тренировку пользователя.
// Тренировка и упражнение должны принадлежать пользователю. Возвращает число добавленных.
func (s *Store) AddSets(ctx context.Context, uid, workoutID, exerciseID, n, reps, weightG int64) (int64, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var added int64
	for i := int64(0); i < n; i++ {
		res, err := tx.ExecContext(ctx, `INSERT INTO workout_sets(user_id, workout_id, exercise_id, reps, weight_g, created_at)
			SELECT ?, w.id, e.id, ?, ?, ? FROM workouts w, exercises e
			WHERE w.id = ? AND w.user_id = ? AND w.deleted_at IS NULL AND e.id = ? AND e.user_id = ?`,
			uid, reps, weightG, db.Now(), workoutID, uid, exerciseID, uid)
		if err != nil {
			return 0, err
		}
		k, _ := res.RowsAffected()
		added += k
	}
	if added == 0 {
		return 0, nil
	}
	return added, tx.Commit()
}

// AddCardio добавляет кардио в тренировку пользователя. Возвращает id (0 — тренировка не найдена).
func (s *Store) AddCardio(ctx context.Context, uid, workoutID int64, c Cardio) (int64, error) {
	res, err := s.DB.ExecContext(ctx, `INSERT INTO workout_cardio(user_id, workout_id, kind, duration_min, distance_m, kcal, created_at)
		SELECT ?, id, ?, ?, ?, ?, ? FROM workouts WHERE id = ? AND user_id = ? AND deleted_at IS NULL`,
		uid, c.Kind, c.DurationMin, c.DistanceM, c.Kcal, db.Now(), workoutID, uid)
	if err != nil {
		return 0, err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return 0, nil
	}
	return res.LastInsertId()
}

// ExerciseSets — все подходы упражнения пользователя по датам (для прогресса).
func (s *Store) ExerciseSets(ctx context.Context, uid, exerciseID int64) ([]Set, error) {
	return s.sets(ctx, `w.user_id = ? AND st.exercise_id = ?`, uid, exerciseID)
}

// AllSets — все подходы пользователя (для списка «Прогресс по упражнениям»).
func (s *Store) AllSets(ctx context.Context, uid int64) ([]Set, error) {
	return s.sets(ctx, `w.user_id = ?`, uid)
}

// SoftDelete / Restore — тренировки, подходы, кардио.
func (s *Store) SoftDelete(ctx context.Context, table string, uid, id int64) (bool, error) {
	return db.SoftDelete(ctx, s.DB, table, uid, id)
}

// Restore снимает пометку удаления.
func (s *Store) Restore(ctx context.Context, table string, uid, id int64) (bool, error) {
	return db.Restore(ctx, s.DB, table, uid, id)
}

// GetSet — подход пользователя.
func (s *Store) GetSet(ctx context.Context, uid, id int64) (*Set, error) {
	sets, err := s.sets(ctx, `w.user_id = ? AND st.id = ?`, uid, id)
	if err != nil || len(sets) == 0 {
		return nil, err
	}
	return &sets[0], nil
}

// UpdateSet меняет повторы и вес подхода.
func (s *Store) UpdateSet(ctx context.Context, uid, id, reps, weightG int64) (bool, error) {
	res, err := s.DB.ExecContext(ctx, `UPDATE workout_sets SET reps = ?, weight_g = ? WHERE id = ? AND user_id = ? AND deleted_at IS NULL`, reps, weightG, id, uid)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n == 1, nil
}

// LastID — id последней (по дате) тренировки пользователя; 0, если тренировок нет.
func (s *Store) LastID(ctx context.Context, uid int64) (int64, error) {
	var id int64
	err := s.DB.QueryRowContext(ctx, `SELECT id FROM workouts WHERE user_id = ? AND deleted_at IS NULL ORDER BY done_on DESC, id DESC LIMIT 1`, uid).Scan(&id)
	if err == sql.ErrNoRows {
		return 0, nil
	}
	return id, err
}

// Copy повторяет тренировку на день day: название, длительность, все подходы и кардио. Возвращает id новой.
func (s *Store) Copy(ctx context.Context, uid, id int64, day string) (int64, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `INSERT INTO workouts(user_id, done_on, title, duration_min, note, created_at)
		SELECT user_id, ?, title, duration_min, '', ? FROM workouts WHERE id = ? AND user_id = ? AND deleted_at IS NULL`, day, db.Now(), id, uid)
	if err != nil {
		return 0, err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return 0, nil
	}
	nid, _ := res.LastInsertId()
	if _, err := tx.ExecContext(ctx, `INSERT INTO workout_sets(user_id, workout_id, exercise_id, reps, weight_g, created_at)
		SELECT user_id, ?, exercise_id, reps, weight_g, ? FROM workout_sets WHERE workout_id = ? AND user_id = ? AND deleted_at IS NULL ORDER BY id`, nid, db.Now(), id, uid); err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO workout_cardio(user_id, workout_id, kind, duration_min, distance_m, kcal, created_at)
		SELECT user_id, ?, kind, duration_min, distance_m, kcal, ? FROM workout_cardio WHERE workout_id = ? AND user_id = ? AND deleted_at IS NULL ORDER BY id`, nid, db.Now(), id, uid); err != nil {
		return 0, err
	}
	return nid, tx.Commit()
}
