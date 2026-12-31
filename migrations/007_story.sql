-- 故事只指向当前修订。旧版本保留当时的文字、日期精度、讲述人和附件顺序。
CREATE TABLE story (
    id TEXT PRIMARY KEY CHECK(length(id)=36),
    owner_id TEXT NOT NULL REFERENCES account(id),
    revision INTEGER NOT NULL CHECK(revision>0),
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
) STRICT;
CREATE INDEX story_owner ON story(owner_id);

CREATE TABLE story_revision (
    story_id TEXT NOT NULL REFERENCES story(id),
    revision INTEGER NOT NULL CHECK(revision>0),
    author_id TEXT NOT NULL REFERENCES account(id),
    title TEXT NOT NULL CHECK(length(title) BETWEEN 1 AND 160),
    body TEXT NOT NULL CHECK(length(body) BETWEEN 1 AND 50000),
    occurred TEXT NOT NULL CHECK(json_type(occurred)='object'),
    place_id TEXT,
    place TEXT NOT NULL CHECK(length(place)<=240),
    narrator_id TEXT REFERENCES person(id),
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY(story_id,revision)
) STRICT;

CREATE TABLE story_person (
    story_id TEXT NOT NULL,
    revision INTEGER NOT NULL,
    position INTEGER NOT NULL CHECK(position>=0),
    person_id TEXT NOT NULL REFERENCES person(id),
    PRIMARY KEY(story_id,revision,position),
    UNIQUE(story_id,revision,person_id),
    FOREIGN KEY(story_id,revision) REFERENCES story_revision(story_id,revision)
) STRICT;

CREATE TABLE story_asset (
    story_id TEXT NOT NULL,
    revision INTEGER NOT NULL,
    position INTEGER NOT NULL CHECK(position>=0),
    asset_id TEXT NOT NULL REFERENCES asset(id),
    PRIMARY KEY(story_id,revision,position),
    UNIQUE(story_id,revision,asset_id),
    FOREIGN KEY(story_id,revision) REFERENCES story_revision(story_id,revision)
) STRICT;
