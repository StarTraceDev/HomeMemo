-- 标签属于故事主人；搜索索引只作查询加速，可由权威表重建，不进入交换记录。
CREATE TABLE tag (
    id TEXT PRIMARY KEY CHECK(length(id)=36),
    owner_id TEXT NOT NULL REFERENCES account(id),
    name TEXT NOT NULL CHECK(length(trim(name)) BETWEEN 1 AND 40),
    UNIQUE(owner_id, name)
) STRICT;
CREATE TABLE story_tag (
    story_id TEXT NOT NULL REFERENCES story(id),
    tag_id TEXT NOT NULL REFERENCES tag(id),
    PRIMARY KEY(story_id, tag_id)
) STRICT;
CREATE INDEX story_tag_tag ON story_tag(tag_id);
CREATE TRIGGER story_tag_owner BEFORE INSERT ON story_tag
WHEN NOT EXISTS (
    SELECT 1 FROM story s JOIN tag t ON t.id=NEW.tag_id WHERE s.id=NEW.story_id AND s.owner_id=t.owner_id
)
BEGIN
    SELECT RAISE(ABORT,'invalid story tag');
END;

CREATE VIRTUAL TABLE search_fts USING fts5(
    kind UNINDEXED,
    item_id UNINDEXED,
    scope_id UNINDEXED,
    unigrams,
    bigrams,
    words,
    tokenize='unicode61'
);
