-- 同一事务扩展媒体格式，保留照片的 ID、归属、导入顺序和原件索引。
ALTER TABLE asset RENAME TO asset_v5;
ALTER TABLE blob RENAME TO blob_v5;
CREATE TABLE blob (
    digest TEXT PRIMARY KEY CHECK (length(digest) = 64 AND digest NOT GLOB '*[^0-9a-f]*'),
    size INTEGER NOT NULL CHECK (size > 0),
    format TEXT NOT NULL CHECK (format IN ('jpeg','png','wav','mp3','m4a')),
    width INTEGER NOT NULL CHECK (width >= 0),
    height INTEGER NOT NULL CHECK (height >= 0),
    CHECK ((format IN ('jpeg','png') AND width>0 AND height>0) OR
           (format IN ('wav','mp3','m4a') AND width=0 AND height=0))
) STRICT;
CREATE TABLE asset (
    id TEXT PRIMARY KEY CHECK (length(id) = 36),
    owner_id TEXT NOT NULL REFERENCES account(id),
    digest TEXT NOT NULL REFERENCES blob(digest),
    original_name TEXT NOT NULL,
    imported_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
) STRICT;
INSERT INTO blob SELECT * FROM blob_v5;
INSERT INTO asset(rowid,id,owner_id,digest,original_name,imported_at)
 SELECT rowid,id,owner_id,digest,original_name,imported_at FROM asset_v5;
DROP TABLE asset_v5;
DROP TABLE blob_v5;
CREATE INDEX asset_owner ON asset(owner_id);
CREATE INDEX asset_digest ON asset(digest);
