-- Этап 3: депозиты, подписки, кредиты и платежи, долги и возвраты.
-- Ставки хранятся в сотых долях процента (12 % = 1200), деньги — в минимальных единицах.

CREATE TABLE deposits (
    id           INTEGER PRIMARY KEY,
    user_id      INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    bank         TEXT NOT NULL,
    amount       INTEGER NOT NULL CHECK (amount > 0),
    currency     TEXT NOT NULL CHECK (currency IN ('TJS','USD')),
    rate_bp      INTEGER NOT NULL DEFAULT 0,
    term_months  INTEGER NOT NULL CHECK (term_months > 0),
    opened_on    TEXT NOT NULL,
    created_at   TEXT NOT NULL,
    deleted_at   TEXT
);
CREATE INDEX deposits_user ON deposits(user_id);

CREATE TABLE subscriptions (
    id              INTEGER PRIMARY KEY,
    user_id         INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name            TEXT NOT NULL,
    amount          INTEGER NOT NULL CHECK (amount > 0),
    currency        TEXT NOT NULL CHECK (currency IN ('TJS','USD')),
    period          TEXT NOT NULL CHECK (period IN ('month','year')),
    next_charge_on  TEXT NOT NULL,
    account_id      INTEGER NOT NULL REFERENCES accounts(id),
    created_at      TEXT NOT NULL,
    deleted_at      TEXT
);
CREATE INDEX subscriptions_user ON subscriptions(user_id);

CREATE TABLE loans (
    id               INTEGER PRIMARY KEY,
    user_id          INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name             TEXT NOT NULL,
    bank             TEXT NOT NULL DEFAULT '',
    initial_amount   INTEGER NOT NULL CHECK (initial_amount > 0),
    monthly_payment  INTEGER NOT NULL CHECK (monthly_payment > 0),
    rate_bp          INTEGER NOT NULL DEFAULT 0,
    term_months      INTEGER NOT NULL DEFAULT 0,
    payment_day      INTEGER NOT NULL DEFAULT 0 CHECK (payment_day BETWEEN 0 AND 31), -- 0 — не задан
    created_at       TEXT NOT NULL,
    deleted_at       TEXT
);
CREATE INDEX loans_user ON loans(user_id);

CREATE TABLE loan_payments (
    id          INTEGER PRIMARY KEY,
    user_id     INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    loan_id     INTEGER NOT NULL REFERENCES loans(id) ON DELETE CASCADE,
    paid_on     TEXT NOT NULL,
    amount      INTEGER NOT NULL CHECK (amount > 0),
    created_at  TEXT NOT NULL,
    deleted_at  TEXT
);
CREATE INDEX loan_payments_loan ON loan_payments(loan_id);

CREATE TABLE debts (
    id           INTEGER PRIMARY KEY,
    user_id      INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    contact_id   INTEGER NOT NULL REFERENCES contacts(id),
    direction    TEXT NOT NULL CHECK (direction IN ('they_owe_me','i_owe')),
    amount       INTEGER NOT NULL CHECK (amount > 0),
    currency     TEXT NOT NULL CHECK (currency IN ('TJS','USD')),
    borrowed_on  TEXT NOT NULL,
    due_on       TEXT,
    note         TEXT NOT NULL DEFAULT '',
    created_at   TEXT NOT NULL,
    deleted_at   TEXT
);
CREATE INDEX debts_user ON debts(user_id);
CREATE INDEX debts_contact ON debts(contact_id);

CREATE TABLE debt_repayments (
    id          INTEGER PRIMARY KEY,
    user_id     INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    debt_id     INTEGER NOT NULL REFERENCES debts(id) ON DELETE CASCADE,
    amount      INTEGER NOT NULL CHECK (amount > 0),
    paid_on     TEXT NOT NULL,
    created_at  TEXT NOT NULL,
    deleted_at  TEXT
);
CREATE INDEX debt_repayments_debt ON debt_repayments(debt_id);
