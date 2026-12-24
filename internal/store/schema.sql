CREATE TABLE users (
  id            TEXT PRIMARY KEY,
  email         TEXT NOT NULL UNIQUE COLLATE NOCASE,
  password_hash TEXT NOT NULL,
  tz            TEXT NOT NULL,
  created_at    INTEGER NOT NULL
) STRICT;

-- Çerezdeki anahtarın yalnızca özeti tutulur; veritabanı sızsa da oturum açılamaz.
CREATE TABLE sessions (
  token_hash BLOB PRIMARY KEY,
  user_id    TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  expires_at INTEGER NOT NULL
) STRICT;

CREATE TABLE categories (
  id         TEXT PRIMARY KEY,
  user_id    TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  name       TEXT NOT NULL,
  color      TEXT NOT NULL,
  version    INTEGER NOT NULL,
  deleted_at INTEGER NOT NULL DEFAULT 0
) STRICT;
CREATE INDEX categories_user ON categories(user_id);

-- start ve deadline, tz bölgesindeki duvar saatidir.
-- *_utc sütunları yalnızca aralık sorgusu içindir ve start/deadline'dan hesaplanır.
CREATE TABLE items (
  id           TEXT PRIMARY KEY,
  user_id      TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  kind         TEXT NOT NULL CHECK (kind IN ('task', 'event')),
  title        TEXT NOT NULL,
  note         TEXT NOT NULL,
  priority     INTEGER NOT NULL,
  category_id  TEXT REFERENCES categories(id),
  start        TEXT,
  duration     INTEGER NOT NULL,
  all_day      INTEGER NOT NULL,
  deadline     TEXT,
  tz           TEXT NOT NULL,
  done_at      INTEGER NOT NULL,
  ical_uid     TEXT,
  start_utc    INTEGER,
  end_utc      INTEGER,
  deadline_utc INTEGER,
  version      INTEGER NOT NULL,
  updated_at   INTEGER NOT NULL,
  deleted_at   INTEGER NOT NULL
) STRICT;
CREATE INDEX items_user ON items(user_id, deleted_at, start_utc);
CREATE UNIQUE INDEX items_ical ON items(user_id, ical_uid) WHERE ical_uid IS NOT NULL AND deleted_at = 0;

CREATE TABLE subtasks (
  item_id  TEXT NOT NULL REFERENCES items(id) ON DELETE CASCADE,
  id       TEXT NOT NULL,
  position INTEGER NOT NULL,
  title    TEXT NOT NULL,
  done     INTEGER NOT NULL,
  PRIMARY KEY (item_id, id)
) STRICT;

CREATE TABLE recurrences (
  item_id  TEXT PRIMARY KEY REFERENCES items(id) ON DELETE CASCADE,
  freq     TEXT NOT NULL,
  interval INTEGER NOT NULL,
  weekdays TEXT NOT NULL,
  until    TEXT NOT NULL,
  count    INTEGER NOT NULL
) STRICT;

CREATE TABLE occurrences (
  item_id       TEXT NOT NULL REFERENCES items(id) ON DELETE CASCADE,
  date          TEXT NOT NULL,
  cancelled     INTEGER NOT NULL,
  done_at       INTEGER NOT NULL,
  done_subtasks TEXT NOT NULL,
  PRIMARY KEY (item_id, date)
) STRICT;

CREATE TABLE reminders (
  item_id  TEXT NOT NULL REFERENCES items(id) ON DELETE CASCADE,
  position INTEGER NOT NULL,
  anchor   TEXT NOT NULL,
  minutes  INTEGER NOT NULL,
  at       TEXT NOT NULL,
  PRIMARY KEY (item_id, position)
) STRICT;

-- Geri alma için her değişikliğin önceki hali.
CREATE TABLE history (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  user_id    TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  created_at INTEGER NOT NULL,
  undone     INTEGER NOT NULL DEFAULT 0,
  changes    TEXT NOT NULL
) STRICT;
