-- 保留原关联，普通读取统一经过视图。Hide recycled items without rewriting their links.
CREATE TABLE trash (
    kind TEXT NOT NULL CHECK(kind IN ('asset','story')),
    item_id TEXT NOT NULL,
    owner_id TEXT NOT NULL REFERENCES account(id),
    deleted_at INTEGER NOT NULL CHECK(deleted_at>0),
    PRIMARY KEY(kind,item_id)
) STRICT;
CREATE TRIGGER trash_owner BEFORE INSERT ON trash
WHEN (NEW.kind='asset' AND NOT EXISTS(SELECT 1 FROM asset WHERE id=NEW.item_id AND owner_id=NEW.owner_id))
  OR (NEW.kind='story' AND NOT EXISTS(SELECT 1 FROM story WHERE id=NEW.item_id AND owner_id=NEW.owner_id))
BEGIN
    SELECT RAISE(ABORT,'invalid trash reference');
END;
CREATE VIEW visible_asset AS SELECT a.rowid AS rowid,a.* FROM asset a
WHERE NOT EXISTS(SELECT 1 FROM trash WHERE kind='asset' AND item_id=a.id);
CREATE VIEW visible_story AS SELECT s.rowid AS rowid,s.* FROM story s
WHERE NOT EXISTS(SELECT 1 FROM trash WHERE kind='story' AND item_id=s.id);

-- 只在本机保留待清理的摘要。Retry interrupted file removal locally after commit.
CREATE TABLE pending_removal (
    digest TEXT PRIMARY KEY CHECK(length(digest)=64 AND digest NOT GLOB '*[^0-9a-f]*')
) STRICT;

-- 仅记录动作和标识，不记录标题或原件名。Keep content out of the local audit trail.
CREATE TABLE trash_event (
    owner_id TEXT NOT NULL REFERENCES account(id),
    action TEXT NOT NULL CHECK(action IN ('move','restore','purge')),
    kind TEXT NOT NULL CHECK(kind IN ('asset','story')),
    item_id TEXT NOT NULL,
    created_at INTEGER NOT NULL
) STRICT;
