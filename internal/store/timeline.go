package store

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strconv"
)

type Comment struct {
	ID        string   `json:"id"`
	AuthorID  *string  `json:"author_id"`
	Author    string   `json:"author"`
	Body      string   `json:"body"`
	Version   int      `json:"version"`
	CreatedAt int64    `json:"created_at"`
	UpdatedAt int64    `json:"updated_at"`
	Notified  []string `json:"-"`
}

type Activity struct {
	ID        string `json:"id"`
	Actor     string `json:"actor"`
	Verb      string `json:"verb"`
	Old       string `json:"old"`
	New       string `json:"new"`
	CreatedAt int64  `json:"created_at"`
}

type Attachment struct {
	ID         string  `json:"id"`
	UploadedBy *string `json:"uploaded_by"`
	Name       string  `json:"name"`
	Type       string  `json:"type"`
	Size       int64   `json:"size"`
	CreatedAt  int64   `json:"created_at"`
	Key        string  `json:"-"`
}

type Timeline struct {
	Creator     string       `json:"creator"`
	Comments    []Comment    `json:"comments"`
	Activities  []Activity   `json:"activities"`
	More        bool         `json:"more"` // riwayat yang lebih lama tidak ikut dikirim
	Attachments []Attachment `json:"attachments"`
}

const (
	maxComments    = 500 // shortcut: semua komentar dikirim sekaligus, buat bertahap jika batas ini perlu dinaikkan
	maxAttachments = 50
	maxActivities  = 200

	maxWorkspaceFiles = 1 << 30 // byte lampiran di satu ruang kerja
	maxUserFiles      = 5 << 30 // byte lampiran satu orang di semua ruang kerja, agar batas di atas tidak diakali dengan membuat ruang kerja baru

	commentSelect = `SELECT x.id, x.author_id, COALESCE(u.name, ''), x.body_html, x.version, x.created_at, x.updated_at
		FROM issue_comments x LEFT JOIN users u ON u.id = x.author_id`
	attachmentSelect = `SELECT x.id, x.uploaded_by, x.file_name, x.mime_type, x.size_bytes, x.created_at, x.storage_key FROM attachments x`
)

func (v *Comment) fields() []any {
	return []any{&v.ID, &v.AuthorID, &v.Author, &v.Body, &v.Version, &v.CreatedAt, &v.UpdatedAt}
}

func (v *Attachment) fields() []any {
	return []any{&v.ID, &v.UploadedBy, &v.Name, &v.Type, &v.Size, &v.CreatedAt, &v.Key}
}

func hasIssue(ctx context.Context, c conn, projectID, issueID string) error {
	var one int
	return notFound(c.row(ctx, "SELECT 1 FROM issues WHERE id = ? AND project_id = ?", issueID, projectID).Scan(&one))
}

func (s *Store) inIssue(ctx context.Context, userID, projectID, issueID, need string, fn func(conn, Project) error) error {
	return s.inProject(ctx, userID, projectID, need, func(c conn, p Project) error {
		if err := hasIssue(ctx, c, projectID, issueID); err != nil {
			return err
		}
		return fn(c, p)
	})
}

func (s *Store) Timeline(ctx context.Context, userID, projectID, issueID string) (t Timeline, err error) {
	if _, err = s.Project(ctx, userID, projectID); err != nil {
		return t, err
	}
	if err = s.row(ctx, "SELECT COALESCE(u.name, '') FROM issues i LEFT JOIN users u ON u.id = i.created_by WHERE i.id = ? AND i.project_id = ?",
		issueID, projectID).Scan(&t.Creator); err != nil {
		return t, notFound(err)
	}
	rows, err := s.rows(ctx, commentSelect+" WHERE x.issue_id = ? ORDER BY x.created_at, x.id", issueID)
	if t.Comments, err = collect(rows, err, func(r *sql.Rows, v *Comment) error { return r.Scan(v.fields()...) }); err != nil {
		return t, err
	}
	rows, err = s.rows(ctx, `SELECT x.id, COALESCE(u.name, ''), x.verb, x.old_value, x.new_value, x.created_at
		FROM issue_activities x LEFT JOIN users u ON u.id = x.actor_id WHERE x.issue_id = ? ORDER BY x.created_at DESC, x.id DESC LIMIT ?`, issueID, maxActivities+1)
	if t.Activities, err = collect(rows, err, func(r *sql.Rows, v *Activity) error {
		return r.Scan(&v.ID, &v.Actor, &v.Verb, &v.Old, &v.New, &v.CreatedAt)
	}); err != nil {
		return t, err
	}
	if len(t.Activities) > maxActivities {
		t.Activities, t.More = t.Activities[:maxActivities], true
	}
	slices.Reverse(t.Activities)
	rows, err = s.rows(ctx, attachmentSelect+" WHERE x.issue_id = ? ORDER BY x.created_at, x.id", issueID)
	t.Attachments, err = collect(rows, err, func(r *sql.Rows, v *Attachment) error { return r.Scan(v.fields()...) })
	return t, err
}

type ProjectActivity struct {
	Activity
	Number int    `json:"number"`
	Title  string `json:"title"`
}

// Activity adalah kejadian terbaru di seluruh proyek: tugas baru, perubahan, dan komentar (tanpa isinya).
func (s *Store) Activity(ctx context.Context, userID, projectID string) ([]ProjectActivity, error) {
	if _, err := s.Project(ctx, userID, projectID); err != nil {
		return nil, err
	}
	rows, err := s.rows(ctx, `SELECT x.id, COALESCE(u.name, ''), x.verb, x.old_value, x.new_value, x.created_at, x.sequence_id, x.title FROM (
		SELECT i.id, i.created_by AS actor_id, 'created' AS verb, '' AS old_value, '' AS new_value, i.created_at, i.sequence_id, i.title FROM issues i WHERE i.project_id = ?
		UNION ALL SELECT a.id, a.actor_id, a.verb, a.old_value, a.new_value, a.created_at, i.sequence_id, i.title FROM issues i JOIN issue_activities a ON a.issue_id = i.id WHERE i.project_id = ?
		UNION ALL SELECT c.id, c.author_id, 'comment', '', '', c.created_at, i.sequence_id, i.title FROM issues i JOIN issue_comments c ON c.issue_id = i.id WHERE i.project_id = ?
		) x LEFT JOIN users u ON u.id = x.actor_id ORDER BY x.created_at DESC, x.id DESC LIMIT 20`, projectID, projectID, projectID)
	return collect(rows, err, func(r *sql.Rows, v *ProjectActivity) error {
		return r.Scan(&v.ID, &v.Actor, &v.Verb, &v.Old, &v.New, &v.CreatedAt, &v.Number, &v.Title)
	})
}

func record(ctx context.Context, c conn, issueID, actorID, verb, old, new string) error {
	_, err := c.exec(ctx, "INSERT INTO issue_activities (id, issue_id, actor_id, verb, old_value, new_value, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)",
		NewID(), issueID, actorID, verb, old, new, now())
	return err
}

// recordChanges membandingkan tugas sebelum dan sesudah diubah, lalu mencatat bedanya.
func recordChanges(ctx context.Context, c conn, actorID string, a, b IssueDetail) error {
	var failed error
	add := func(verb, old, new string) {
		if failed == nil {
			failed = record(ctx, c, b.ID, actorID, verb, old, new)
		}
	}
	name := func(q, id string) (v string) {
		if failed == nil {
			failed = c.row(ctx, q, id).Scan(&v)
		}
		return v
	}
	text := func(verb string, old, new *string) {
		x, y := "", ""
		if old != nil {
			x = *old
		}
		if new != nil {
			y = *new
		}
		if x != y {
			add(verb, x, y)
		}
	}
	links := func(verb, q string, old, new []string) {
		for _, id := range old {
			if !slices.Contains(new, id) {
				add(verb, name(q, id), "")
			}
		}
		for _, id := range new {
			if !slices.Contains(old, id) {
				add(verb, "", name(q, id))
			}
		}
	}
	number := func(v *int) *string {
		if v == nil {
			return nil
		}
		n := strconv.Itoa(*v)
		return &n
	}
	reference := func(verb, q string, old, new *string) {
		x, y := "", ""
		if old != nil {
			x = *old
		}
		if new != nil {
			y = *new
		}
		if x == y {
			return
		}
		if old != nil {
			x = name(q, x)
		}
		if new != nil {
			y = name(q, y)
		}
		add(verb, x, y)
	}
	text("title", &a.Title, &b.Title)
	if a.Description != b.Description {
		add("description", "", "")
	}
	if a.StateID != b.StateID {
		const q = "SELECT name FROM states WHERE id = ?"
		add("state", name(q, a.StateID), name(q, b.StateID))
	}
	text("priority", &a.Priority, &b.Priority)
	links("assignee", "SELECT name FROM users WHERE id = ?", a.Assignees, b.Assignees)
	links("label", "SELECT name FROM labels WHERE id = ?", a.Labels, b.Labels)
	text("start_date", a.StartDate, b.StartDate)
	text("due_date", a.DueDate, b.DueDate)
	text("estimate", number(a.Estimate), number(b.Estimate))
	reference("parent", "SELECT CAST(sequence_id AS TEXT) FROM issues WHERE id = ?", a.ParentID, b.ParentID)
	reference("cycle", "SELECT name FROM cycles WHERE id = ?", a.CycleID, b.CycleID)
	reference("module", "SELECT name FROM modules WHERE id = ?", a.ModuleID, b.ModuleID)
	return failed
}

func commentByID(ctx context.Context, c conn, issueID, id string) (v Comment, err error) {
	err = c.row(ctx, commentSelect+" WHERE x.id = ? AND x.issue_id = ?", id, issueID).Scan(v.fields()...)
	return v, notFound(err)
}

func countFor(ctx context.Context, c conn, q, issueID string) (n int, err error) {
	err = c.row(ctx, q, issueID).Scan(&n)
	return n, err
}

// CreateComment terbuka untuk semua yang dapat melihat proyek, termasuk tamu.
func (s *Store) CreateComment(ctx context.Context, userID, projectID, issueID, id, body string) (out Comment, err error) {
	err = s.inIssue(ctx, userID, projectID, issueID, RoleGuest, func(c conn, p Project) error {
		if out, err = commentByID(ctx, c, issueID, id); err == nil {
			if out.AuthorID == nil || *out.AuthorID != userID {
				return ErrConflict
			}
			return nil // pengiriman ulang
		} else if !errors.Is(err, ErrNotFound) {
			return err
		}
		n, err := countFor(ctx, c, "SELECT COUNT(*) FROM issue_comments WHERE issue_id = ?", issueID)
		if err != nil {
			return err
		}
		if n >= maxComments {
			return InvalidError("Satu tugas maksimal memiliki 500 komentar.")
		}
		t := now()
		if _, err := c.exec(ctx, "INSERT INTO issue_comments (id, issue_id, author_id, body_html, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)",
			id, issueID, userID, body, t, t); err != nil {
			return err
		}
		if out, err = commentByID(ctx, c, issueID, id); err != nil {
			return err
		}
		follow, err := followers(ctx, c, issueID)
		if err != nil {
			return err
		}
		var note notice
		note.add(NoteMention, mentions(body))
		note.add(NoteComment, follow)
		out.Notified, err = note.send(ctx, c, p, userID, target{issue: issueID, comment: id})
		return err
	})
	if isUnique(err) { // ID dipakai komentar di tugas lain
		return Comment{}, ErrConflict
	}
	if err != nil {
		return Comment{}, err
	}
	return out, nil
}

func (s *Store) UpdateComment(ctx context.Context, userID, projectID, issueID, id string, version int, body string) (out Comment, err error) {
	err = s.inIssue(ctx, userID, projectID, issueID, RoleGuest, func(c conn, p Project) error {
		cur, err := commentByID(ctx, c, issueID, id)
		if err != nil {
			return err
		}
		if cur.AuthorID == nil || *cur.AuthorID != userID {
			return ErrForbidden
		}
		if cur.Version != version {
			return ErrStale
		}
		if _, err := c.exec(ctx, "UPDATE issue_comments SET body_html = ?, version = version + 1, updated_at = ? WHERE id = ?", body, now(), id); err != nil {
			return err
		}
		if out, err = commentByID(ctx, c, issueID, id); err != nil {
			return err
		}
		var note notice
		note.add(NoteMention, added(mentions(cur.Body), mentions(body)))
		out.Notified, err = note.send(ctx, c, p, userID, target{issue: issueID, comment: id})
		return err
	})
	return out, err
}

func (s *Store) DeleteComment(ctx context.Context, userID, projectID, issueID, id string) error {
	return s.inIssue(ctx, userID, projectID, issueID, RoleGuest, func(c conn, p Project) error {
		cur, err := commentByID(ctx, c, issueID, id)
		if err != nil {
			return err
		}
		if p.Role != RoleAdmin && (cur.AuthorID == nil || *cur.AuthorID != userID) {
			return ErrForbidden
		}
		_, err = c.exec(ctx, "DELETE FROM issue_comments WHERE id = ?", id)
		return err
	})
}

// CanAttach diperiksa sebelum isi berkas diterima, agar yang tidak berhak tidak dapat memenuhi disk.
func (s *Store) CanAttach(ctx context.Context, userID, projectID, issueID string, size int64) error {
	p, err := s.Project(ctx, userID, projectID)
	if err != nil {
		return err
	}
	if err := hasIssue(ctx, s.conn, projectID, issueID); err != nil {
		return err
	}
	if rank(p.Role) < rank(RoleMember) {
		return ErrForbidden
	}
	return fileRoom(ctx, s.conn, p, userID, size)
}

// fileRoom menjaga agar unggahan tidak memenuhi disk.
// shortcut: unggahan bersamaan di proyek berbeda bisa sedikit melewati batas, kunci workspace jika batasnya harus tepat.
func fileRoom(ctx context.Context, c conn, p Project, userID string, size int64) error {
	var workspace, own int64
	if err := c.row(ctx, `SELECT CAST(COALESCE(SUM(x.size_bytes), 0) AS BIGINT) FROM attachments x JOIN issues i ON i.id = x.issue_id
		JOIN projects p ON p.id = i.project_id WHERE p.workspace_id = ?`, p.WorkspaceID).Scan(&workspace); err != nil {
		return err
	}
	if workspace+size > maxWorkspaceFiles {
		return InvalidError("Lampiran di ruang kerja ini sudah mencapai batas 1 GB. Hapus yang tidak dipakai.")
	}
	if err := c.row(ctx, "SELECT CAST(COALESCE(SUM(size_bytes), 0) AS BIGINT) FROM attachments WHERE uploaded_by = ?", userID).Scan(&own); err != nil {
		return err
	}
	if own+size > maxUserFiles {
		return InvalidError("Lampiran yang Anda unggah sudah mencapai batas 5 GB. Hapus yang tidak dipakai.")
	}
	return nil
}

// AddAttachment mencatat berkas yang sudah disimpan. added bernilai false jika ID itu sudah pernah tercatat.
func (s *Store) AddAttachment(ctx context.Context, userID, projectID, issueID string, in Attachment) (out Attachment, added bool, err error) {
	err = s.inIssue(ctx, userID, projectID, issueID, RoleMember, func(c conn, p Project) error {
		if err := c.row(ctx, attachmentSelect+" WHERE x.id = ? AND x.issue_id = ?", in.ID, issueID).Scan(out.fields()...); err == nil {
			if out.UploadedBy == nil || *out.UploadedBy != userID {
				return ErrConflict
			}
			return nil // pengiriman ulang
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		n, err := countFor(ctx, c, "SELECT COUNT(*) FROM attachments WHERE issue_id = ?", issueID)
		if err != nil {
			return err
		}
		if n >= maxAttachments {
			return InvalidError("Satu tugas maksimal memiliki 50 lampiran.")
		}
		if err := fileRoom(ctx, c, p, userID, in.Size); err != nil {
			return err
		}
		in.UploadedBy, in.CreatedAt = &userID, now()
		if _, err := c.exec(ctx, "INSERT INTO attachments (id, issue_id, uploaded_by, file_name, mime_type, size_bytes, storage_key, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)",
			in.ID, issueID, userID, in.Name, in.Type, in.Size, in.Key, in.CreatedAt); err != nil {
			return err
		}
		out, added = in, true
		return record(ctx, c, issueID, userID, "attachment", "", in.Name)
	})
	if isUnique(err) {
		err = ErrConflict
	}
	if err != nil {
		return Attachment{}, false, err
	}
	return out, added, nil
}

func (s *Store) Attachment(ctx context.Context, userID, projectID, id string) (v Attachment, err error) {
	if _, err = s.Project(ctx, userID, projectID); err != nil {
		return v, err
	}
	err = s.row(ctx, attachmentSelect+" JOIN issues i ON i.id = x.issue_id WHERE x.id = ? AND i.project_id = ?", id, projectID).Scan(v.fields()...)
	return v, notFound(err)
}

func (s *Store) DeleteAttachment(ctx context.Context, userID, projectID, issueID, id string) error {
	return s.inIssue(ctx, userID, projectID, issueID, RoleMember, func(c conn, p Project) error {
		var v Attachment
		if err := c.row(ctx, attachmentSelect+" WHERE x.id = ? AND x.issue_id = ?", id, issueID).Scan(v.fields()...); err != nil {
			return notFound(err)
		}
		if p.Role != RoleAdmin && (v.UploadedBy == nil || *v.UploadedBy != userID) {
			return ErrForbidden
		}
		if err := dropFiles(ctx, c, "x.id = ?", id); err != nil {
			return err
		}
		if _, err := c.exec(ctx, "DELETE FROM attachments WHERE id = ?", id); err != nil {
			return err
		}
		return record(ctx, c, issueID, userID, "attachment", v.Name, "")
	})
}

// dropFiles menjadwalkan penghapusan berkas di disk dalam transaksi yang sama dengan
// penghapusan datanya. where selalu konstanta di kode.
func dropFiles(ctx context.Context, c conn, where string, args ...any) error {
	rows, err := c.rows(ctx, "SELECT x.storage_key FROM attachments x JOIN issues i ON i.id = x.issue_id WHERE "+where, args...)
	keys, err := collect(rows, err, func(r *sql.Rows, v *string) error { return r.Scan(v) })
	for _, k := range keys {
		if err == nil {
			err = enqueue(ctx, c, JobDeleteFile, k, 0)
		}
	}
	return err
}
