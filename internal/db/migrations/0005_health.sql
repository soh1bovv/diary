-- Этап 4: вес, шаги, питание, избранная еда, профиль тела.

CREATE TABLE weight_logs (
    id           INTEGER PRIMARY KEY,
    user_id      INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    measured_on  TEXT NOT NULL,                       -- YYYY-MM-DD, одна запись в день
    grams        INTEGER NOT NULL CHECK (grams > 0),  -- 76,4 кг = 76400
    created_at   TEXT NOT NULL,
    UNIQUE (user_id, measured_on)
);

CREATE TABLE step_logs (
    id          INTEGER PRIMARY KEY,
    user_id     INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    logged_on   TEXT NOT NULL,                        -- YYYY-MM-DD, одна запись в день
    steps       INTEGER NOT NULL CHECK (steps >= 0),
    created_at  TEXT NOT NULL,
    UNIQUE (user_id, logged_on)
);

CREATE TABLE food_entries (
    id          INTEGER PRIMARY KEY,
    user_id     INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    eaten_on    TEXT NOT NULL,
    meal        TEXT NOT NULL CHECK (meal IN ('breakfast','lunch','dinner','snack')),
    dish        TEXT NOT NULL,
    kcal        INTEGER NOT NULL CHECK (kcal >= 0),
    protein_g   INTEGER NOT NULL DEFAULT 0 CHECK (protein_g >= 0),
    created_at  TEXT NOT NULL,
    deleted_at  TEXT
);
CREATE INDEX food_entries_user_day ON food_entries(user_id, eaten_on);

CREATE TABLE favorite_foods (
    id          INTEGER PRIMARY KEY,
    user_id     INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name        TEXT NOT NULL,
    kcal        INTEGER NOT NULL CHECK (kcal >= 0),
    protein_g   INTEGER NOT NULL DEFAULT 0,
    created_at  TEXT NOT NULL,
    deleted_at  TEXT
);
CREATE INDEX favorite_foods_user ON favorite_foods(user_id);

CREATE TABLE body_profile (
    user_id       INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    height_cm     INTEGER NOT NULL DEFAULT 0,
    birth_year    INTEGER NOT NULL DEFAULT 0,
    sex           TEXT NOT NULL DEFAULT '' CHECK (sex IN ('', 'm', 'f')),
    activity      INTEGER NOT NULL DEFAULT 0,   -- коэффициент × 1000: 1550 = 1,55
    fat_tenths    INTEGER NOT NULL DEFAULT 0,   -- процент жира × 10: 180 = 18 %
    created_at    TEXT NOT NULL,
    updated_at    TEXT NOT NULL
);
