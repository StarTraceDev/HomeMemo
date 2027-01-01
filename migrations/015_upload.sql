-- 上传进度只在本机有效，不进入交换包。Local upload checkpoints are excluded from exports.
CREATE TABLE upload (
    id TEXT PRIMARY KEY CHECK(length(id)=36),
    owner_id TEXT NOT NULL REFERENCES account(id),
    name TEXT NOT NULL,
    size INTEGER NOT NULL CHECK(size>0 AND size<=10737418240),
    digest TEXT NOT NULL CHECK(length(digest)=64 AND digest NOT GLOB '*[^a-f0-9]*'),
    received INTEGER NOT NULL DEFAULT 0 CHECK(received BETWEEN 0 AND size),
    asset_id TEXT REFERENCES asset(id) ON DELETE CASCADE,
    UNIQUE(owner_id,digest,size,name)
) STRICT;
