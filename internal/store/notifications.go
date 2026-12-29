package store

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"slices"
	"time"

	"sprintline/internal/auth"
)

const (
	JobPush = "push"
	// JobDigest berisi ID pengguna yang notifikasi belum terbacanya akan dikirim lewat email.
	JobDigest   = "digest"
	digestDelay = 5 * time.Minute
	// Yang sedang membuka tugasnya sempat menandai sudah dibaca, sehingga perangkatnya tidak ikut berbunyi.
	pushDelay = 3 * time.Second

	NoteMention  = "mention"
	NoteAssigned = "assigned"
	NoteComment  = "comment"

	maxNotifications = 100
	maxDevices       = 10
)

type Notification struct {
	ID         string `json:"id"`
	Type       string `json:"type"`
	Actor      string `json:"actor"`
	IssueID    string `json:"issue_id,omitempty"`
	PageID     string `json:"page_id,omitempty"`
	Number     int    `json:"number"`
	Title      string `json:"title"`
	Identifier string `json:"identifier"`
	Workspace  string `json:"workspace"`
	Read       bool   `json:"read"`
	CreatedAt  int64  `json:"created_at"`
}

// PushJob dibuat untuk tiap perangkat, sehingga satu perangkat yang gagal tidak mengulang yang lain.
type PushJob struct {
	Notification string `json:"n"`
	Subscription string `json:"s"`
}

type PushTarget struct {
	Endpoint, P256dh, Auth string
	English                bool
	Note                   Notification
}

const (
	// Akses diperiksa saat membaca, jadi notifikasi hilang begitu aksesnya dicabut.
	// Syaratnya sama dengan projectRole yang tidak kosong.
	noteFrom = ` FROM notifications n LEFT JOIN issues i ON i.id = n.issue_id LEFT JOIN pages g ON g.id = n.page_id
		JOIN projects p ON p.id = COALESCE(i.project_id, g.project_id)
		JOIN workspaces k ON k.id = p.workspace_id
		JOIN workspace_members w ON w.workspace_id = p.workspace_id AND w.user_id = n.user_id
		LEFT JOIN project_members m ON m.project_id = p.id AND m.user_id = n.user_id
		LEFT JOIN users a ON a.id = n.actor_id
		WHERE (w.role = 'admin' OR m.role IS NOT NULL OR (w.role = 'member' AND p.network_type = 'public'))
		AND (g.id IS NULL OR g.access_type = 'public' OR g.created_by = n.user_id) AND `
	noteSelect = `SELECT n.id, n.type, COALESCE(a.name, ''), COALESCE(n.issue_id, ''), COALESCE(n.page_id, ''), COALESCE(i.sequence_id, 0), COALESCE(i.title, g.name), p.identifier, k.slug,
		CASE WHEN n.read_at IS NULL THEN 0 ELSE 1 END, n.created_at` + noteFrom
)

func (v *Notification) scan(scan func(...any) error) error {
	var read int
	err := scan(&v.ID, &v.Type, &v.Actor, &v.IssueID, &v.PageID, &v.Number, &v.Title, &v.Identifier, &v.Workspace, &read, &v.CreatedAt)
	v.Read = read == 1
	return err
}

func (s *Store) notes(ctx context.Context, where string, args ...any) ([]Notification, error) {
	rows, err := s.rows(ctx, noteSelect+where, args...)
	return collect(rows, err, func(r *sql.Rows, v *Notification) error { return v.scan(r.Scan) })
}

// shortcut: hanya 100 terbaru yang dapat dilihat, buat bertahap jika ada yang membutuhkan lebih lama.
func (s *Store) Notifications(ctx context.Context, userID string) ([]Notification, error) {
	return s.notes(ctx, "n.user_id = ? ORDER BY n.created_at DESC, n.id DESC LIMIT ?", userID, maxNotifications)
}

func (s *Store) Unread(ctx context.Context, userID string) (n int, err error) {
	err = s.row(ctx, "SELECT COUNT(*)"+noteFrom+"n.user_id = ? AND n.read_at IS NULL", userID).Scan(&n)
	return n, err
}

// ReadNotifications menandai satu tugas atau halaman, atau semuanya jika targetID kosong. Yang datang
// setelah until belum sempat dilihat, jadi dibiarkan.
func (s *Store) ReadNotifications(ctx context.Context, userID, targetID string, until int64) (int64, error) {
	q, args := "UPDATE notifications SET read_at = ? WHERE user_id = ? AND read_at IS NULL AND created_at <= ?", []any{now(), userID, until}
	if targetID != "" {
		q, args = q+" AND COALESCE(issue_id, page_id) = ?", append(args, targetID)
	}
	return s.exec(ctx, q, args...)
}

var mentionPattern = regexp.MustCompile(`<span data-mention="([0-9a-f-]{36})">`)

// mentions membaca HTML yang sudah dibersihkan, sehingga tanda "<" di dalam teks tidak bisa menyamar.
func mentions(html string) (ids []string) {
	for _, m := range mentionPattern.FindAllStringSubmatch(html, -1) {
		ids = append(ids, m[1])
	}
	return unique(ids)
}

func added(old, new []string) []string {
	return slices.DeleteFunc(slices.Clone(new), func(id string) bool { return slices.Contains(old, id) })
}

// notice mengumpulkan penerima satu kejadian. Setiap orang hanya mendapat satu notifikasi,
// yaitu jenis yang pertama ditambahkan.
type notice struct {
	order []string
	kind  map[string]string
}

func (n *notice) add(typ string, ids []string) {
	if n.kind == nil {
		n.kind = map[string]string{}
	}
	for _, id := range ids {
		if n.kind[id] == "" {
			n.kind[id] = typ
			n.order = append(n.order, id)
		}
	}
}

// target adalah tempat kejadiannya: tugas (dengan atau tanpa komentar) atau halaman.
type target struct{ issue, page, comment string }

func nullable(s string) sql.NullString { return sql.NullString{String: s, Valid: s != ""} }

// send menyimpan notifikasi beserta job pengirimannya dalam transaksi perubahan itu sendiri.
// Pelaku dan orang tanpa akses dilewati. Hasilnya adalah penerimanya.
func (n *notice) send(ctx context.Context, c conn, p Project, actorID string, at target) (sent []string, err error) {
	if len(n.order) == 0 || len(n.order) == 1 && n.order[0] == actorID {
		return nil, nil
	}
	all, err := people(ctx, c, p)
	if err != nil {
		return nil, err
	}
	slices.Sort(n.order) // urutan kunci yang tetap
	for _, id := range n.order {
		if id == actorID || !slices.ContainsFunc(all, func(v Person) bool { return v.UserID == id }) {
			continue
		}
		var one int
		err := c.row(ctx, `SELECT 1 FROM notifications WHERE user_id = ? AND COALESCE(issue_id, page_id) = ? AND type = ? AND read_at IS NULL
			AND COALESCE(comment_id, '') = ? LIMIT 1`, id, at.issue+at.page, n.kind[id], at.comment).Scan(&one)
		if err == nil {
			continue // yang sama masih menunggu dibaca
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		note, t := NewID(), now()
		if _, err := c.exec(ctx, "INSERT INTO notifications (id, user_id, issue_id, page_id, comment_id, actor_id, type, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)",
			note, id, nullable(at.issue), nullable(at.page), nullable(at.comment), actorID, n.kind[id], t); err != nil {
			return nil, err
		}
		rows, err := c.rows(ctx, "SELECT x.id FROM push_subscriptions x JOIN sessions s ON s.id = x.session_id WHERE x.user_id = ? AND s.expires_at > ?", id, t)
		devices, err := collect(rows, err, func(r *sql.Rows, v *string) error { return r.Scan(v) })
		if err != nil {
			return nil, err
		}
		for _, d := range devices {
			if err := enqueue(ctx, c, JobPush, PushJob{note, d}, pushDelay); err != nil {
				return nil, err
			}
		}
		if err := enqueue(ctx, c, JobDigest, id, digestDelay); err != nil {
			return nil, err
		}
		sent = append(sent, id)
	}
	return sent, nil
}

// followers adalah pembuat, penanggung jawab, dan semua yang pernah berkomentar.
func followers(ctx context.Context, c conn, issueID string) ([]string, error) {
	rows, err := c.rows(ctx, `SELECT created_by FROM issues WHERE id = ? AND created_by IS NOT NULL
		UNION SELECT user_id FROM issue_assignees WHERE issue_id = ?
		UNION SELECT author_id FROM issue_comments WHERE issue_id = ? AND author_id IS NOT NULL`, issueID, issueID, issueID)
	return collect(rows, err, func(r *sql.Rows, v *string) error { return r.Scan(v) })
}

func notifyIssue(ctx context.Context, c conn, p Project, actorID string, old, new IssueDetail) ([]string, error) {
	var n notice
	n.add(NoteAssigned, added(old.Assignees, new.Assignees))
	n.add(NoteMention, added(mentions(old.Description), mentions(new.Description)))
	return n.send(ctx, c, p, actorID, target{issue: new.ID})
}

// Digest mengembalikan notifikasi yang perlu diemail. Kosong jika semuanya sudah dibaca atau
// dikirim, atau jika yang tersisa masih terlalu baru: job miliknya sendiri akan menyusul,
// sehingga paling banyak satu email tiap digestDelay.
func (s *Store) Digest(ctx context.Context, userID string) (u User, list []Notification, err error) {
	err = s.row(ctx, "SELECT id, name, email, email_off, english FROM users WHERE id = ?", userID).Scan(&u.ID, &u.Name, &u.Email, &u.EmailOff, &u.English)
	if err != nil || u.EmailOff {
		return u, nil, notFound(err)
	}
	list, err = s.notes(ctx, "n.user_id = ? AND n.read_at IS NULL AND n.emailed_at IS NULL ORDER BY n.created_at DESC, n.id DESC LIMIT ?", userID, maxNotifications)
	if len(list) == 0 || list[len(list)-1].CreatedAt > now()-digestDelay.Milliseconds() {
		return u, nil, err
	}
	return u, list, err
}

func (s *Store) DigestSent(ctx context.Context, list []Notification) error {
	return s.tx(ctx, func(c conn) error {
		for _, v := range list {
			if _, err := c.exec(ctx, "UPDATE notifications SET emailed_at = ? WHERE id = ?", now(), v.ID); err != nil {
				return err
			}
		}
		return nil
	})
}

// PushTarget mengembalikan ErrNotFound jika tidak perlu dikirim lagi: sudah dibaca, akses
// dicabut, atau perangkatnya sudah keluar atau dipakai akun lain.
func (s *Store) PushTarget(ctx context.Context, j PushJob) (t PushTarget, err error) {
	var userID string
	err = s.row(ctx, `SELECT x.user_id, x.endpoint, x.p256dh, x.auth, u.english FROM push_subscriptions x
		JOIN sessions s ON s.id = x.session_id JOIN users u ON u.id = x.user_id WHERE x.id = ? AND s.expires_at > ?`, j.Subscription, now()).
		Scan(&userID, &t.Endpoint, &t.P256dh, &t.Auth, &t.English)
	if err == nil {
		err = t.Note.scan(s.row(ctx, noteSelect+"n.id = ? AND n.user_id = ? AND n.read_at IS NULL", j.Notification, userID).Scan)
	}
	return t, notFound(err)
}

// Subscribe mendaftarkan perangkat untuk sesi ini. Perangkat yang sama berpindah ke akun terakhir.
func (s *Store) Subscribe(ctx context.Context, userID, session, endpoint, p256dh, key string) error {
	return s.tx(ctx, func(c conn) error {
		if err := c.lock(ctx, "users", userID); err != nil {
			return err
		}
		var sessionID string
		if err := c.row(ctx, "SELECT id FROM sessions WHERE token_hash = ? AND user_id = ?", auth.HashToken(session), userID).Scan(&sessionID); err != nil {
			return notFound(err)
		}
		if _, err := c.exec(ctx, "DELETE FROM push_subscriptions WHERE session_id = ? AND endpoint <> ?", sessionID, endpoint); err != nil {
			return err
		}
		// ID ikut diganti agar job untuk pemilik sebelumnya tidak sampai ke perangkat ini.
		if _, err := c.exec(ctx, `INSERT INTO push_subscriptions (id, user_id, session_id, endpoint, p256dh, auth, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (endpoint) DO UPDATE SET id = excluded.id, user_id = excluded.user_id, session_id = excluded.session_id,
			p256dh = excluded.p256dh, auth = excluded.auth, created_at = excluded.created_at`,
			NewID(), userID, sessionID, endpoint, p256dh, key, now()); err != nil {
			return err
		}
		_, err := c.exec(ctx, `DELETE FROM push_subscriptions WHERE user_id = ? AND id NOT IN
			(SELECT id FROM push_subscriptions WHERE user_id = ? ORDER BY created_at DESC, id DESC LIMIT ?)`, userID, userID, maxDevices)
		return err
	})
}

func (s *Store) Unsubscribe(ctx context.Context, userID, endpoint string) error {
	_, err := s.exec(ctx, "DELETE FROM push_subscriptions WHERE endpoint = ? AND user_id = ?", endpoint, userID)
	return err
}

func (s *Store) DropSubscription(ctx context.Context, id string) error {
	_, err := s.exec(ctx, "DELETE FROM push_subscriptions WHERE id = ?", id)
	return err
}

func (s *Store) SetEmailOff(ctx context.Context, userID string, off bool) error {
	_, err := s.exec(ctx, "UPDATE users SET email_off = ? WHERE id = ?", Flag(off), userID)
	return err
}

func (s *Store) SetEnglish(ctx context.Context, userID string, on bool) error {
	_, err := s.exec(ctx, "UPDATE users SET english = ? WHERE id = ?", Flag(on), userID)
	return err
}

// Flag mengubah bool menjadi 0 atau 1, karena kolomnya berupa angka di kedua database.
func Flag(v bool) int {
	if v {
		return 1
	}
	return 0
}
