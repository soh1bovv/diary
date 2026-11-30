-- Переводы между счетами, счета у платежей и долгов, категория подписки,
-- мягкое удаление веса, шагов и самочувствия.

-- Перевод: со счёта списывается amount_from, на счёт приходит amount_to
-- (при одной валюте суммы равны, при обмене — по курсу). Не трата и не доход.
CREATE TABLE transfers (
    id               INTEGER PRIMARY KEY,
    user_id          INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    from_account_id  INTEGER NOT NULL REFERENCES accounts(id),
    to_account_id    INTEGER NOT NULL REFERENCES accounts(id),
    amount_from      INTEGER NOT NULL CHECK (amount_from > 0),
    amount_to        INTEGER NOT NULL CHECK (amount_to > 0),
    occurred_on      TEXT NOT NULL,
    note             TEXT NOT NULL DEFAULT '',
    created_at       TEXT NOT NULL,
    deleted_at       TEXT
);
CREATE INDEX transfers_user_date ON transfers(user_id, occurred_on);

-- Со счёта: платёж по кредиту списывается, выданный долг списывается, взятый — приходит,
-- возврат долга приходит (мне вернули) или списывается (я вернул). NULL — счёт не выбран.
ALTER TABLE loan_payments ADD COLUMN account_id INTEGER REFERENCES accounts(id);
ALTER TABLE debts ADD COLUMN account_id INTEGER REFERENCES accounts(id);
ALTER TABLE debt_repayments ADD COLUMN account_id INTEGER REFERENCES accounts(id);

-- Категория, в которую записывается трата по кнопке «Оплачено».
ALTER TABLE subscriptions ADD COLUMN category_id INTEGER REFERENCES categories(id);

ALTER TABLE weight_logs ADD COLUMN deleted_at TEXT;
ALTER TABLE step_logs ADD COLUMN deleted_at TEXT;
ALTER TABLE mood_logs ADD COLUMN deleted_at TEXT;
