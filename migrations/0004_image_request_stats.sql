CREATE TABLE IF NOT EXISTS image_request_stats (
    repository        TEXT NOT NULL,
    reference         TEXT NOT NULL,
    stat_date         TEXT NOT NULL,
    request_count     INTEGER NOT NULL DEFAULT 0,
    last_requested_at TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (repository, reference, stat_date)
);

CREATE INDEX IF NOT EXISTS idx_image_request_stats_date
    ON image_request_stats(stat_date);
CREATE INDEX IF NOT EXISTS idx_image_request_stats_repo
    ON image_request_stats(repository, reference);

CREATE TABLE IF NOT EXISTS access_log_state (
    path       TEXT PRIMARY KEY,
    inode      INTEGER NOT NULL DEFAULT 0,
    offset     INTEGER NOT NULL DEFAULT 0,
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);
