CREATE TABLE IF NOT EXISTS repository_metadata (
    name        TEXT PRIMARY KEY,
    description TEXT NOT NULL DEFAULT '',
    readme      TEXT NOT NULL DEFAULT '',
    category    TEXT NOT NULL DEFAULT 'docker',
    website     TEXT NOT NULL DEFAULT '',
    visible     INTEGER NOT NULL DEFAULT 1,
    created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    updated_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);

CREATE TABLE IF NOT EXISTS repository_files (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    repository    TEXT NOT NULL,
    filename      TEXT NOT NULL,
    original_name TEXT NOT NULL,
    content_type  TEXT NOT NULL DEFAULT 'application/octet-stream',
    size_bytes    INTEGER NOT NULL DEFAULT 0,
    created_at    TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    UNIQUE (repository, filename)
);

CREATE INDEX IF NOT EXISTS idx_repository_files_repository
    ON repository_files(repository, id);
