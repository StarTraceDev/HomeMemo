-- 同一事务扩展媒体格式：视频沿用内容摘要去重并记录时长，新增后台转码任务与派生记录。
-- 任务和派生记录是本地状态，可由原件重建，不进入交换记录。
-- 重建 blob 以放宽格式约束。迁移事务内暂时关闭外键执行，提交前仍由 foreign_key_check 全量核对；
-- 引用 blob 的触发器先移除再按原定义重建，避免改名时解析到暂时缺失的表。
DROP TRIGGER portrait_photo;
DROP TRIGGER residence_photo;
CREATE TABLE blob_v14 (
    digest TEXT PRIMARY KEY CHECK (length(digest) = 64 AND digest NOT GLOB '*[^0-9a-f]*'),
    size INTEGER NOT NULL CHECK (size > 0),
    format TEXT NOT NULL CHECK (format IN ('jpeg','png','wav','mp3','m4a','mp4','mov','m4v','mkv','webm','avi')),
    width INTEGER NOT NULL CHECK (width >= 0),
    height INTEGER NOT NULL CHECK (height >= 0),
    duration_ms INTEGER NOT NULL DEFAULT 0 CHECK (duration_ms >= 0),
    CHECK ((format IN ('jpeg','png') AND width>0 AND height>0 AND duration_ms=0) OR
           (format IN ('wav','mp3','m4a') AND width=0 AND height=0 AND duration_ms=0) OR
           (format IN ('mp4','mov','m4v','mkv','webm','avi') AND width>=0 AND height>=0))
) STRICT;
INSERT INTO blob_v14(digest,size,format,width,height) SELECT digest,size,format,width,height FROM blob;
DROP TABLE blob;
ALTER TABLE blob_v14 RENAME TO blob;
CREATE TRIGGER portrait_photo BEFORE INSERT ON portrait
WHEN NOT EXISTS (
    SELECT 1 FROM person p JOIN account c ON c.archive_id=p.archive_id
    JOIN asset a ON a.owner_id=c.id JOIN blob b ON b.digest=a.digest
    WHERE p.id=NEW.person_id AND a.id=NEW.asset_id AND b.format IN ('jpeg','png')
)
BEGIN
    SELECT RAISE(ABORT,'invalid portrait');
END;
CREATE TRIGGER residence_photo BEFORE INSERT ON residence
WHEN NEW.photo<>'' AND NOT EXISTS (
    SELECT 1 FROM person p JOIN account c ON c.archive_id=p.archive_id
    JOIN asset a ON a.owner_id=c.id JOIN blob b ON b.digest=a.digest
    WHERE p.id=NEW.person_id AND a.id=NEW.photo AND b.format IN ('jpeg','png')
)
BEGIN
    SELECT RAISE(ABORT,'invalid residence photo');
END;

-- 同一原件、用途和参数版本只有一个任务；重试复用同一行并累计尝试次数。
CREATE TABLE job (
    id TEXT PRIMARY KEY CHECK (length(id) = 36),
    kind TEXT NOT NULL CHECK (kind IN ('video_preview')),
    digest TEXT NOT NULL REFERENCES blob(digest),
    version INTEGER NOT NULL CHECK (version > 0),
    state TEXT NOT NULL CHECK (state IN ('queued','running','done','failed','cancelled')),
    attempts INTEGER NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    progress INTEGER NOT NULL DEFAULT 0 CHECK (progress BETWEEN 0 AND 100),
    error TEXT NOT NULL DEFAULT '',
    lease_until TEXT,
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (kind, digest, version)
) STRICT;
CREATE INDEX job_state ON job(state);

-- 派生文件不随档案导出；记录摘要用于发布和每次读取前核对完整性。
CREATE TABLE rendition (
    digest TEXT NOT NULL REFERENCES blob(digest),
    kind TEXT NOT NULL CHECK (kind IN ('poster','preview')),
    version INTEGER NOT NULL CHECK (version > 0),
    size INTEGER NOT NULL CHECK (size > 0),
    sha256 TEXT NOT NULL CHECK (length(sha256) = 64 AND sha256 NOT GLOB '*[^0-9a-f]*'),
    width INTEGER NOT NULL CHECK (width >= 0),
    height INTEGER NOT NULL CHECK (height >= 0),
    duration_ms INTEGER NOT NULL DEFAULT 0 CHECK (duration_ms >= 0),
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (digest, kind, version)
) STRICT;
