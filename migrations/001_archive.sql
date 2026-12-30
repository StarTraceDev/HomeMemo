CREATE TABLE schema_migrations (
    version INTEGER PRIMARY KEY CHECK (version > 0),
    checksum TEXT NOT NULL,
    applied_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
) STRICT;

-- 一个本地目录只容纳一份档案，初始版本必须对应已执行的迁移。
CREATE TABLE archive (
    id TEXT PRIMARY KEY CHECK (length(id) = 32),
    singleton INTEGER NOT NULL UNIQUE DEFAULT 1 CHECK (singleton = 1),
    created_version INTEGER NOT NULL REFERENCES schema_migrations(version),
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
) STRICT;
