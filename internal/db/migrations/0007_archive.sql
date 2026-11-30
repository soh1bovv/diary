-- Свои категории и счета: скрытые не показываются в формах, но остаются в истории операций.
ALTER TABLE accounts ADD COLUMN archived_at TEXT;
ALTER TABLE categories ADD COLUMN archived_at TEXT;
