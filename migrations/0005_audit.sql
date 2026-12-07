CREATE TABLE IF NOT EXISTS audit (
    id       INTEGER PRIMARY KEY AUTOINCREMENT,
    username TEXT NOT NULL,
    action   TEXT NOT NULL,
    target   TEXT NOT NULL DEFAULT '',
    result   TEXT NOT NULL DEFAULT '',
    created  INTEGER NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_audit_created
    ON audit(created DESC, id DESC);
