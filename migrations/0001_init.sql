PRAGMA foreign_keys = ON;

CREATE TABLE IF NOT EXISTS users (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    username      TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    created_at    TEXT NOT NULL DEFAULT (datetime('now'))
);

CREATE TABLE IF NOT EXISTS repositories (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    name       TEXT NOT NULL UNIQUE,
    upstream   TEXT NOT NULL DEFAULT 'docker.io',
    created_at TEXT NOT NULL DEFAULT (datetime('now')),
    updated_at TEXT NOT NULL DEFAULT (datetime('now'))
);

CREATE TABLE IF NOT EXISTS image_tags (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    repo_id    INTEGER NOT NULL REFERENCES repositories(id) ON DELETE CASCADE,
    tag        TEXT NOT NULL,
    digest     TEXT NOT NULL,
    size_bytes INTEGER NOT NULL DEFAULT 0,
    pulled_at  TEXT,
    UNIQUE (repo_id, tag)
);

CREATE TABLE IF NOT EXISTS stats_daily (
    id                INTEGER PRIMARY KEY AUTOINCREMENT,
    repo_id           INTEGER NOT NULL REFERENCES repositories(id) ON DELETE CASCADE,
    stat_date         TEXT NOT NULL,
    pull_count        INTEGER NOT NULL DEFAULT 0,
    bytes_transferred INTEGER NOT NULL DEFAULT 0,
    UNIQUE (repo_id, stat_date)
);

CREATE INDEX IF NOT EXISTS idx_stats_daily_repo_date ON stats_daily(repo_id, stat_date);
CREATE INDEX IF NOT EXISTS idx_stats_daily_date ON stats_daily(stat_date);
