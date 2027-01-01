-- 恢复凭据不进入备份。Recovery credentials and audit events stay local.
CREATE TABLE recovery (
    owner_id TEXT PRIMARY KEY REFERENCES account(id),
    salt BLOB NOT NULL CHECK(length(salt)=16),
    verifier BLOB NOT NULL CHECK(length(verifier)=32)
) STRICT;
CREATE TABLE recovery_event (
    owner_id TEXT NOT NULL REFERENCES account(id),
    action TEXT NOT NULL CHECK(action IN ('issued','activated','rejected','used')),
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
) STRICT;
