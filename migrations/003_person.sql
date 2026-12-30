-- 人物与登录账号独立。姓名、别名和地点不作为身份键。
CREATE TABLE person (
    id TEXT PRIMARY KEY CHECK (length(id) = 36),
    archive_id TEXT NOT NULL REFERENCES archive(id),
    revision INTEGER NOT NULL DEFAULT 1 CHECK (revision > 0),
    name TEXT NOT NULL CHECK (length(trim(name)) BETWEEN 1 AND 120),
    aliases TEXT NOT NULL CHECK (json_type(aliases) = 'array'),
    birth TEXT CHECK (birth IS NULL OR json_type(birth) = 'object'),
    death TEXT CHECK (death IS NULL OR json_type(death) = 'object'),
    bio TEXT NOT NULL,
    notes TEXT NOT NULL,
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
) STRICT;

-- 相同地名未必指同一处，先按记录分开，修正名称保留原地点标识。
CREATE TABLE person_place (
    id TEXT PRIMARY KEY CHECK (length(id) = 36),
    person_id TEXT NOT NULL REFERENCES person(id),
    kind TEXT NOT NULL CHECK (kind IN ('birth','death')),
    name TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 240),
    UNIQUE(person_id, kind)
) STRICT;
