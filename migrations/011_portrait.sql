-- 只保存管理员明确选择的关联。原件、媒体授权与故事附件保持独立。
CREATE TABLE portrait (
    person_id TEXT NOT NULL REFERENCES person(id),
    stage TEXT NOT NULL CHECK(stage IN ('youth','adult','senior')),
    asset_id TEXT NOT NULL REFERENCES asset(id),
    PRIMARY KEY(person_id,stage)
) STRICT;

-- 正常写入与备份恢复都必须校验媒体归属及类型。
CREATE TRIGGER portrait_photo BEFORE INSERT ON portrait
WHEN NOT EXISTS (
    SELECT 1 FROM person p JOIN account c ON c.archive_id=p.archive_id
    JOIN asset a ON a.owner_id=c.id JOIN blob b ON b.digest=a.digest
    WHERE p.id=NEW.person_id AND a.id=NEW.asset_id AND b.format IN ('jpeg','png')
)
BEGIN
    SELECT RAISE(ABORT,'invalid portrait');
END;

CREATE TRIGGER portrait_immutable BEFORE UPDATE ON portrait
BEGIN
    SELECT RAISE(ABORT,'replace portrait instead');
END;
