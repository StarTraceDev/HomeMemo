-- 待接受的提名不随归档迁移。Outstanding nominations are local and expire with the current role.
CREATE TABLE nomination (
    id TEXT NOT NULL UNIQUE,
    root TEXT PRIMARY KEY REFERENCES branch_manager(root) ON DELETE CASCADE,
    previous TEXT NOT NULL REFERENCES viewer(person_id),
    nominee TEXT NOT NULL REFERENCES viewer_secret(person_id) ON DELETE CASCADE,
    scope TEXT NOT NULL,
    CHECK(previous<>nominee)
) STRICT;
CREATE TABLE handover_event (
    id TEXT NOT NULL,
    action TEXT NOT NULL CHECK(action IN ('nominate','accept','cancel')),
    actor TEXT NOT NULL,
    root TEXT NOT NULL,
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
) STRICT;
