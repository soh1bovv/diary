-- Настройки пользователя (скрытые разделы) и тренировки.

CREATE TABLE user_prefs (
    user_id     INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    key         TEXT NOT NULL,       -- например «hide:loans»
    value       TEXT NOT NULL,
    created_at  TEXT NOT NULL,
    PRIMARY KEY (user_id, key)
);

-- Справочник упражнений пользователя (для силовых).
CREATE TABLE exercises (
    id           INTEGER PRIMARY KEY,
    user_id      INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name         TEXT NOT NULL,
    created_at   TEXT NOT NULL,
    archived_at  TEXT
);
CREATE INDEX exercises_user ON exercises(user_id);

CREATE TABLE workouts (
    id            INTEGER PRIMARY KEY,
    user_id       INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    done_on       TEXT NOT NULL,                 -- YYYY-MM-DD
    title         TEXT NOT NULL DEFAULT '',      -- «Грудь и спина»
    duration_min  INTEGER NOT NULL DEFAULT 0,
    note          TEXT NOT NULL DEFAULT '',
    created_at    TEXT NOT NULL,
    deleted_at    TEXT
);
CREATE INDEX workouts_user_day ON workouts(user_id, done_on);

-- Подход силового упражнения: повторы × вес (граммы; 0 — свой вес).
CREATE TABLE workout_sets (
    id           INTEGER PRIMARY KEY,
    user_id      INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    workout_id   INTEGER NOT NULL REFERENCES workouts(id) ON DELETE CASCADE,
    exercise_id  INTEGER NOT NULL REFERENCES exercises(id),
    reps         INTEGER NOT NULL CHECK (reps > 0),
    weight_g     INTEGER NOT NULL DEFAULT 0 CHECK (weight_g >= 0),
    created_at   TEXT NOT NULL,
    deleted_at   TEXT
);
CREATE INDEX workout_sets_workout ON workout_sets(workout_id);

-- Кардио: вид, время, дистанция (метры), калории.
CREATE TABLE workout_cardio (
    id            INTEGER PRIMARY KEY,
    user_id       INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    workout_id    INTEGER NOT NULL REFERENCES workouts(id) ON DELETE CASCADE,
    kind          TEXT NOT NULL,
    duration_min  INTEGER NOT NULL DEFAULT 0,
    distance_m    INTEGER NOT NULL DEFAULT 0,
    kcal          INTEGER NOT NULL DEFAULT 0,
    created_at    TEXT NOT NULL,
    deleted_at    TEXT
);
CREATE INDEX workout_cardio_workout ON workout_cardio(workout_id);

-- Упражнения по умолчанию для уже существующих пользователей.
INSERT INTO exercises(user_id, name, created_at)
SELECT u.id, e.name, strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
FROM users u, (SELECT 'Жим лёжа' AS name, 0 AS o UNION ALL SELECT 'Приседания', 1 UNION ALL SELECT 'Становая тяга', 2
               UNION ALL SELECT 'Жим стоя', 3 UNION ALL SELECT 'Тяга в наклоне', 4 UNION ALL SELECT 'Подтягивания', 5
               UNION ALL SELECT 'Отжимания', 6 UNION ALL SELECT 'Выпады', 7) e
ORDER BY u.id, e.o;
