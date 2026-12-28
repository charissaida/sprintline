-- +goose Up
CREATE TABLE notifications (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    issue_id TEXT NOT NULL REFERENCES issues(id) ON DELETE CASCADE,
    -- Komentar yang dihapus membawa notifikasinya, sehingga isinya tidak tertinggal.
    comment_id TEXT REFERENCES issue_comments(id) ON DELETE CASCADE,
    actor_id TEXT REFERENCES users(id) ON DELETE SET NULL,
    type TEXT NOT NULL CHECK (type IN ('mention', 'assigned', 'comment')),
    read_at BIGINT,
    emailed_at BIGINT,
    created_at BIGINT NOT NULL
);
CREATE INDEX notifications_user ON notifications(user_id, created_at);
CREATE INDEX notifications_issue ON notifications(issue_id);
CREATE INDEX notifications_comment ON notifications(comment_id);
CREATE INDEX notifications_actor ON notifications(actor_id);
CREATE INDEX notifications_created ON notifications(created_at);
-- Terikat pada sesi: keluar, sesi berakhir, atau reset password menghentikan push ke perangkat itu.
CREATE TABLE push_subscriptions (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    session_id TEXT NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
    endpoint TEXT NOT NULL UNIQUE,
    p256dh TEXT NOT NULL,
    auth TEXT NOT NULL,
    created_at BIGINT NOT NULL
);
CREATE INDEX push_subscriptions_user ON push_subscriptions(user_id);
CREATE INDEX push_subscriptions_session ON push_subscriptions(session_id);
ALTER TABLE users ADD COLUMN email_off INTEGER NOT NULL DEFAULT 0;
-- Bahasa terakhir yang dipakai di aplikasi, untuk email dan push.
ALTER TABLE users ADD COLUMN english INTEGER NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE users DROP COLUMN email_off;
ALTER TABLE users DROP COLUMN english;
DROP TABLE push_subscriptions;
DROP TABLE notifications;
