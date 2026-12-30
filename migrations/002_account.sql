-- 首次初始化只允许一个管理员。账号 ID 独立于档案和人物，后续成员另行授权。
CREATE TABLE account (
    id TEXT PRIMARY KEY CHECK (length(id) = 32),
    archive_id TEXT NOT NULL REFERENCES archive(id),
    role TEXT NOT NULL CHECK (role = 'admin'),
    profile TEXT NOT NULL CHECK (profile = 'argon2id-v19-m65536-t3-p1'),
    salt BLOB NOT NULL CHECK (length(salt) = 16),
    verifier BLOB NOT NULL CHECK (length(verifier) = 32),
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (archive_id, role)
) STRICT;
