-- 一个内容摘要只存一份字节，不合并各次导入的归属和元数据。
CREATE TABLE blob (
    digest TEXT PRIMARY KEY CHECK (length(digest) = 64 AND digest NOT GLOB '*[^0-9a-f]*'),
    size INTEGER NOT NULL CHECK (size > 0),
    format TEXT NOT NULL CHECK (format IN ('jpeg','png')),
    width INTEGER NOT NULL CHECK (width > 0),
    height INTEGER NOT NULL CHECK (height > 0)
) STRICT;
CREATE TABLE asset (
    id TEXT PRIMARY KEY CHECK (length(id) = 36),
    owner_id TEXT NOT NULL REFERENCES account(id),
    digest TEXT NOT NULL REFERENCES blob(digest),
    original_name TEXT NOT NULL,
    imported_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
) STRICT;
CREATE INDEX asset_owner ON asset(owner_id);
CREATE INDEX asset_digest ON asset(digest);
