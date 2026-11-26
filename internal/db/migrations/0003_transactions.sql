-- Этап 2: траты и доходы (одна таблица), мягкое удаление через deleted_at.
-- Бюджет категории — categories.monthly_budget (создан в 0001).

CREATE TABLE transactions (
    id           INTEGER PRIMARY KEY,
    user_id      INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    kind         TEXT NOT NULL CHECK (kind IN ('expense','income')),
    account_id   INTEGER NOT NULL REFERENCES accounts(id),
    category_id  INTEGER NOT NULL REFERENCES categories(id),
    amount       INTEGER NOT NULL CHECK (amount > 0),  -- минимальные единицы, всегда положительная
    currency     TEXT NOT NULL CHECK (currency IN ('TJS','USD')),
    occurred_on  TEXT NOT NULL,                        -- YYYY-MM-DD в часовом поясе DIARY_TZ
    note         TEXT NOT NULL DEFAULT '',             -- первая строка — короткое название
    created_at   TEXT NOT NULL,
    deleted_at   TEXT
);
CREATE INDEX transactions_user_date ON transactions(user_id, kind, occurred_on);
CREATE INDEX transactions_account ON transactions(account_id);
