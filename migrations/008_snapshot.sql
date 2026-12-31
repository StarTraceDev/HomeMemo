-- 原件清理必须先通过外键检查，导出结束后释放对应引用。
CREATE TABLE snapshot_item (
    snapshot_id TEXT NOT NULL CHECK(length(snapshot_id)=36),
    digest TEXT NOT NULL REFERENCES blob(digest) ON DELETE RESTRICT,
    PRIMARY KEY(snapshot_id,digest)
) STRICT;
CREATE INDEX snapshot_digest ON snapshot_item(digest);
