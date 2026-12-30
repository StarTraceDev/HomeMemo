-- 两个外键都带档案 ID，禁止用其他档案中的人物拼接关系。
CREATE UNIQUE INDEX person_archive_id ON person(archive_id, id);

CREATE TABLE relationship (
    id TEXT PRIMARY KEY CHECK (length(id) = 36),
    archive_id TEXT NOT NULL,
    from_id TEXT NOT NULL,
    to_id TEXT NOT NULL,
    kind TEXT NOT NULL CHECK (kind IN (
        'parent','biological','adoptive','step','foster',
        'spouse','formerSpouse','sibling','halfSibling','unknown'
    )),
    status TEXT NOT NULL CHECK (status IN ('uncertain','confirmed')),
    started TEXT CHECK (started IS NULL OR json_type(started) = 'object'),
    ended TEXT CHECK (ended IS NULL OR json_type(ended) = 'object'),
    revision INTEGER NOT NULL DEFAULT 1 CHECK (revision > 0),
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    is_parent INTEGER GENERATED ALWAYS AS (kind IN ('parent','biological','adoptive','step','foster')) VIRTUAL,
    FOREIGN KEY (archive_id, from_id) REFERENCES person(archive_id, id),
    FOREIGN KEY (archive_id, to_id) REFERENCES person(archive_id, id),
    CHECK (from_id <> to_id),
    CHECK (is_parent OR from_id < to_id)
) STRICT;

-- 对称关系只记一份。前配偶可记录多段不同日期的婚姻。
CREATE UNIQUE INDEX relationship_pair ON relationship(
    from_id, to_id, kind,
    CASE WHEN kind = 'formerSpouse' THEN coalesce(started,'') ELSE '' END,
    CASE WHEN kind = 'formerSpouse' THEN coalesce(ended,'') ELSE '' END
);
CREATE INDEX relationship_target ON relationship(to_id);
