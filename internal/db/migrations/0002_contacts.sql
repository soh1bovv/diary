-- Этап 1: контакты, теги, связи между людьми.

CREATE TABLE contacts (
    id            INTEGER PRIMARY KEY,
    user_id       INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name          TEXT NOT NULL,
    phone         TEXT NOT NULL DEFAULT '',
    description   TEXT NOT NULL DEFAULT '',  -- «Кто это»: «Одноклассник, сидели за одной партой»
    occupation    TEXT NOT NULL DEFAULT '',  -- «Чем занимается»
    how_met       TEXT NOT NULL DEFAULT '',  -- «Где и как познакомились»
    birthday      TEXT,                      -- «MM-DD», год не обязателен
    note          TEXT NOT NULL DEFAULT '',  -- свободные заметки
    memory_skip   INTEGER NOT NULL DEFAULT 0, -- «В архив» в «Вспомнить людей»: больше не спрашивать
    last_seen_at  TEXT,
    created_at    TEXT NOT NULL,
    deleted_at    TEXT
);
CREATE INDEX contacts_user ON contacts(user_id, deleted_at);

CREATE TABLE tags (
    id          INTEGER PRIMARY KEY,
    user_id     INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name        TEXT NOT NULL,
    sort        INTEGER NOT NULL DEFAULT 0,
    created_at  TEXT NOT NULL,
    UNIQUE (user_id, name)
);

CREATE TABLE contact_tags (
    user_id     INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    contact_id  INTEGER NOT NULL REFERENCES contacts(id) ON DELETE CASCADE,
    tag_id      INTEGER NOT NULL REFERENCES tags(id) ON DELETE CASCADE,
    created_at  TEXT NOT NULL,
    PRIMARY KEY (contact_id, tag_id)
);
CREATE INDEX contact_tags_user ON contact_tags(user_id);

-- «Связи» на карточке контакта: «Фарход · одноклассник».
CREATE TABLE contact_links (
    id          INTEGER PRIMARY KEY,
    user_id     INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    contact_id  INTEGER NOT NULL REFERENCES contacts(id) ON DELETE CASCADE,
    other_id    INTEGER NOT NULL REFERENCES contacts(id) ON DELETE CASCADE,
    label       TEXT NOT NULL DEFAULT '',
    created_at  TEXT NOT NULL
);
CREATE INDEX contact_links_contact ON contact_links(contact_id);

-- Теги по умолчанию для уже существующих пользователей.
INSERT INTO tags(user_id, name, sort, created_at)
SELECT u.id, t.name, t.sort, strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
FROM users u, (SELECT 'Друзья' AS name, 0 AS sort UNION ALL SELECT 'Школа', 1 UNION ALL SELECT 'Вуз', 2
               UNION ALL SELECT 'Семья', 3 UNION ALL SELECT 'Юрист', 4 UNION ALL SELECT 'Работа', 5) t;
