-- +goose Up
CREATE TABLE pages (
    id TEXT PRIMARY KEY,
    project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    body_html TEXT NOT NULL DEFAULT '',
    is_locked INTEGER NOT NULL DEFAULT 0,
    -- 'private' hanya terlihat oleh pembuatnya.
    access_type TEXT NOT NULL CHECK (access_type IN ('public', 'private')),
    version INTEGER NOT NULL DEFAULT 1,
    created_by TEXT REFERENCES users(id) ON DELETE SET NULL,
    created_at BIGINT NOT NULL,
    updated_at BIGINT NOT NULL
);
CREATE INDEX pages_project ON pages(project_id);
CREATE INDEX pages_creator ON pages(created_by);
CREATE TABLE views (
    id TEXT PRIMARY KEY,
    project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    layout TEXT NOT NULL CHECK (layout IN ('list', 'board', 'table')),
    filters_json TEXT NOT NULL,
    access_type TEXT NOT NULL CHECK (access_type IN ('public', 'private')),
    created_by TEXT REFERENCES users(id) ON DELETE SET NULL
);
CREATE INDEX views_project ON views(project_id);
CREATE INDEX views_creator ON views(created_by);
-- Sebutan di halaman tidak memiliki tugas. SQLite tidak dapat melonggarkan NOT NULL, jadi tabelnya disalin.
CREATE TABLE notifications_new (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    issue_id TEXT REFERENCES issues(id) ON DELETE CASCADE,
    page_id TEXT REFERENCES pages(id) ON DELETE CASCADE,
    comment_id TEXT REFERENCES issue_comments(id) ON DELETE CASCADE,
    actor_id TEXT REFERENCES users(id) ON DELETE SET NULL,
    type TEXT NOT NULL CHECK (type IN ('mention', 'assigned', 'comment')),
    read_at BIGINT,
    emailed_at BIGINT,
    created_at BIGINT NOT NULL,
    CHECK ((issue_id IS NULL) <> (page_id IS NULL))
);
INSERT INTO notifications_new (id, user_id, issue_id, comment_id, actor_id, type, read_at, emailed_at, created_at)
    SELECT id, user_id, issue_id, comment_id, actor_id, type, read_at, emailed_at, created_at FROM notifications;
DROP TABLE notifications;
ALTER TABLE notifications_new RENAME TO notifications;
CREATE INDEX notifications_user ON notifications(user_id, created_at);
CREATE INDEX notifications_issue ON notifications(issue_id);
CREATE INDEX notifications_page ON notifications(page_id);
CREATE INDEX notifications_comment ON notifications(comment_id);
CREATE INDEX notifications_actor ON notifications(actor_id);
CREATE INDEX notifications_created ON notifications(created_at);

-- +goose Down
DELETE FROM notifications WHERE issue_id IS NULL;
DROP INDEX notifications_page;
ALTER TABLE notifications RENAME TO notifications_old;
CREATE TABLE notifications (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    issue_id TEXT NOT NULL REFERENCES issues(id) ON DELETE CASCADE,
    comment_id TEXT REFERENCES issue_comments(id) ON DELETE CASCADE,
    actor_id TEXT REFERENCES users(id) ON DELETE SET NULL,
    type TEXT NOT NULL CHECK (type IN ('mention', 'assigned', 'comment')),
    read_at BIGINT,
    emailed_at BIGINT,
    created_at BIGINT NOT NULL
);
INSERT INTO notifications SELECT id, user_id, issue_id, comment_id, actor_id, type, read_at, emailed_at, created_at FROM notifications_old;
DROP TABLE notifications_old;
CREATE INDEX notifications_user ON notifications(user_id, created_at);
CREATE INDEX notifications_issue ON notifications(issue_id);
CREATE INDEX notifications_comment ON notifications(comment_id);
CREATE INDEX notifications_actor ON notifications(actor_id);
CREATE INDEX notifications_created ON notifications(created_at);
DROP TABLE views;
DROP TABLE pages;
