-- 人物与账号分离。向成员展示的只有另行授权的资料。
CREATE TABLE owner_binding (
    owner_id TEXT PRIMARY KEY REFERENCES account(id),
    person_id TEXT NOT NULL UNIQUE REFERENCES person(id)
) STRICT;
CREATE TABLE viewer (
    person_id TEXT PRIMARY KEY REFERENCES person(id),
    login TEXT NOT NULL UNIQUE COLLATE NOCASE CHECK(length(login) BETWEEN 3 AND 48)
) STRICT;
-- 不进入交换记录。恢复后重新核验并设定访问密码。
CREATE TABLE viewer_secret (
    person_id TEXT PRIMARY KEY REFERENCES viewer(person_id),
    salt BLOB NOT NULL CHECK(length(salt)=16),
    verifier BLOB NOT NULL CHECK(length(verifier)=32)
) STRICT;
CREATE TABLE visibility (
    owner_id TEXT NOT NULL REFERENCES owner_binding(owner_id),
    kind TEXT NOT NULL CHECK(kind IN ('story','asset')),
    item_id TEXT NOT NULL,
    revision INTEGER NOT NULL CHECK(revision>0),
    rule TEXT NOT NULL CHECK(json_type(rule)='object'),
    approved TEXT NOT NULL CHECK(json_type(approved)='array'),
    PRIMARY KEY(kind,item_id)
) STRICT;
