-- +goose Up
CREATE TABLE issue_comments (
    id TEXT PRIMARY KEY,
    issue_id TEXT NOT NULL REFERENCES issues(id) ON DELETE CASCADE,
    author_id TEXT REFERENCES users(id) ON DELETE SET NULL,
    body_html TEXT NOT NULL,
    version INTEGER NOT NULL DEFAULT 1,
    created_at BIGINT NOT NULL,
    updated_at BIGINT NOT NULL
);
CREATE INDEX issue_comments_issue ON issue_comments(issue_id, created_at);
-- old_value dan new_value berisi nama saat itu, agar riwayat tetap terbaca setelah status atau label dihapus.
CREATE TABLE issue_activities (
    id TEXT PRIMARY KEY,
    issue_id TEXT NOT NULL REFERENCES issues(id) ON DELETE CASCADE,
    actor_id TEXT REFERENCES users(id) ON DELETE SET NULL,
    verb TEXT NOT NULL,
    old_value TEXT NOT NULL DEFAULT '',
    new_value TEXT NOT NULL DEFAULT '',
    created_at BIGINT NOT NULL
);
CREATE INDEX issue_activities_issue ON issue_activities(issue_id, created_at);
CREATE TABLE attachments (
    id TEXT PRIMARY KEY,
    issue_id TEXT NOT NULL REFERENCES issues(id) ON DELETE CASCADE,
    uploaded_by TEXT REFERENCES users(id) ON DELETE SET NULL,
    file_name TEXT NOT NULL,
    mime_type TEXT NOT NULL,
    size_bytes BIGINT NOT NULL,
    storage_key TEXT NOT NULL UNIQUE,
    created_at BIGINT NOT NULL
);
CREATE INDEX attachments_issue ON attachments(issue_id, created_at);
-- Deskripsi lama berupa teks biasa dan sekarang menjadi HTML.
UPDATE issues SET description = '<p>' || REPLACE(REPLACE(REPLACE(REPLACE(REPLACE(REPLACE(description,
    '&', '&amp;'), '<', '&lt;'), '>', '&gt;'), char(13), ''), char(10) || char(10), '</p><p>'), char(10), '<br>') || '</p>'
    WHERE description <> '';

-- +goose Down
-- Deskripsi tetap berupa HTML.
DROP TABLE attachments;
DROP TABLE issue_activities;
DROP TABLE issue_comments;
