-- 任命仅覆盖当时已确认的支系内部亲子关系，关系调整不能自动扩权。
CREATE TABLE branch_manager (
    root TEXT PRIMARY KEY REFERENCES person(id),
    manager TEXT NOT NULL REFERENCES viewer(person_id)
) STRICT;
CREATE TABLE branch_scope (
    root TEXT NOT NULL REFERENCES branch_manager(root) ON DELETE CASCADE,
    link TEXT NOT NULL UNIQUE REFERENCES relationship(id),
    PRIMARY KEY(root,link)
) STRICT;
CREATE VIEW branch_edges AS
WITH RECURSIVE tree(root,id) AS (
    SELECT root,root FROM branch_manager
    UNION
    SELECT t.root,r.to_id FROM tree t JOIN relationship r ON t.id=r.from_id
    WHERE r.status='confirmed' AND r.kind IN ('parent','biological')
)
SELECT t.root,r.id AS link FROM tree t JOIN relationship r ON t.id=r.from_id
WHERE r.status='confirmed' AND r.kind IN ('parent','biological');

CREATE TABLE branch_event (
    position INTEGER PRIMARY KEY CHECK(position>0),
    actor TEXT NOT NULL REFERENCES person(id),
    action TEXT NOT NULL CHECK(action IN ('assign','revoke','dates')),
    root TEXT NOT NULL REFERENCES person(id),
    target TEXT NOT NULL,
    created_at TEXT NOT NULL,
    digest TEXT NOT NULL CHECK(length(digest)=64)
) STRICT;

-- 只改日期不影响职责。关系换人、改类或降为存疑会收回原授权。
CREATE TRIGGER branch_prune AFTER UPDATE OF from_id,to_id,kind,status ON relationship
WHEN OLD.from_id<>NEW.from_id OR OLD.to_id<>NEW.to_id OR OLD.kind<>NEW.kind OR OLD.status<>NEW.status
BEGIN
    DELETE FROM branch_scope WHERE link=NEW.id OR (root,link) NOT IN (SELECT root,link FROM branch_edges);
END;
