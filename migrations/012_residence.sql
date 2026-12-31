-- 地点名称、精确地址、房屋照片关联分别控制可见性。
CREATE TABLE residence (
    id TEXT PRIMARY KEY CHECK(length(id)=36),
    person_id TEXT NOT NULL REFERENCES person(id),
    name TEXT NOT NULL CHECK(length(name) BETWEEN 1 AND 240),
    period TEXT NOT NULL CHECK(length(period)<=120),
    address TEXT NOT NULL CHECK(length(address)<=500),
    photo TEXT NOT NULL
) STRICT;
CREATE INDEX residence_person ON residence(person_id);
CREATE TRIGGER residence_photo BEFORE INSERT ON residence
WHEN NEW.photo<>'' AND NOT EXISTS (
    SELECT 1 FROM person p JOIN account c ON c.archive_id=p.archive_id
    JOIN asset a ON a.owner_id=c.id JOIN blob b ON a.digest=b.digest
    WHERE p.id=NEW.person_id AND a.id=NEW.photo AND b.format IN ('jpeg','png')
)
BEGIN
    SELECT RAISE(ABORT,'invalid residence photo');
END;
CREATE TRIGGER residence_immutable BEFORE UPDATE ON residence
BEGIN
    SELECT RAISE(ABORT,'replace residence instead');
END;
CREATE TRIGGER residence_asset_delete BEFORE DELETE ON asset
WHEN EXISTS (SELECT 1 FROM residence WHERE photo=OLD.id)
BEGIN
    SELECT RAISE(ABORT,'referenced residence photo');
END;

ALTER TABLE visibility RENAME TO visibility_v11;
CREATE TABLE visibility (
    owner_id TEXT NOT NULL REFERENCES owner_binding(owner_id),
    kind TEXT NOT NULL CHECK(kind IN ('story','asset','home','address')),
    item_id TEXT NOT NULL,
    revision INTEGER NOT NULL CHECK(revision>0),
    rule TEXT NOT NULL CHECK(json_type(rule)='object'),
    approved TEXT NOT NULL CHECK(json_type(approved)='array'),
    PRIMARY KEY(kind,item_id)
) STRICT;
INSERT INTO visibility SELECT * FROM visibility_v11 ORDER BY rowid;
DROP TABLE visibility_v11;
