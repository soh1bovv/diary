-- Этап 5: самочувствие, одна запись в день.

CREATE TABLE mood_logs (
    id          INTEGER PRIMARY KEY,
    user_id     INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    day         TEXT NOT NULL,
    score       INTEGER NOT NULL CHECK (score BETWEEN 1 AND 5),
    created_at  TEXT NOT NULL,
    UNIQUE (user_id, day)
);
