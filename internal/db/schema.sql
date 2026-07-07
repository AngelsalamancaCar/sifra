CREATE TABLE settings (
  key   TEXT PRIMARY KEY,
  value TEXT NOT NULL
);

CREATE TABLE categories (
  id         INTEGER PRIMARY KEY,
  name_es    TEXT NOT NULL,
  name_en    TEXT NOT NULL,
  bucket     TEXT NOT NULL CHECK (bucket IN ('esencial','discrecional','ahorro','deuda')),
  sort_order INTEGER NOT NULL DEFAULT 0,
  archived   INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE income_sources (
  id         INTEGER PRIMARY KEY,
  name       TEXT NOT NULL,
  amount     INTEGER NOT NULL,
  recurrence TEXT NOT NULL CHECK (recurrence IN ('mensual','unico')),
  month      TEXT,
  active     INTEGER NOT NULL DEFAULT 1
);

CREATE TABLE debts (
  id          INTEGER PRIMARY KEY,
  name        TEXT NOT NULL,
  balance     INTEGER NOT NULL,
  apr         REAL NOT NULL,
  min_payment INTEGER NOT NULL,
  notes       TEXT NOT NULL DEFAULT '',
  active      INTEGER NOT NULL DEFAULT 1
);

CREATE TABLE allocations (
  id             INTEGER PRIMARY KEY,
  month          TEXT NOT NULL,
  category_id    INTEGER NOT NULL REFERENCES categories(id),
  planned_amount INTEGER NOT NULL,
  UNIQUE (month, category_id)
);

CREATE TABLE recurring_expenses (
  id           INTEGER PRIMARY KEY,
  name         TEXT NOT NULL,
  category_id  INTEGER NOT NULL REFERENCES categories(id),
  amount       INTEGER NOT NULL,
  day_of_month INTEGER NOT NULL DEFAULT 1 CHECK (day_of_month BETWEEN 1 AND 28),
  active       INTEGER NOT NULL DEFAULT 1
);

CREATE TABLE expenses (
  id           INTEGER PRIMARY KEY,
  date         TEXT NOT NULL,
  month        TEXT NOT NULL,
  category_id  INTEGER NOT NULL REFERENCES categories(id),
  debt_id      INTEGER REFERENCES debts(id),
  description  TEXT NOT NULL,
  amount       INTEGER NOT NULL,
  kind         TEXT NOT NULL CHECK (kind IN ('programado','no_programado','esperado')),
  recurring_id INTEGER REFERENCES recurring_expenses(id),
  status       TEXT NOT NULL CHECK (status IN ('esperado','registrado'))
);
CREATE INDEX idx_expenses_month ON expenses(month);
