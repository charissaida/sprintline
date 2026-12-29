package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"sprintline/internal/auth"
)

const (
	RoleAdmin  = "admin"
	RoleMember = "member"
	RoleGuest  = "guest"

	InviteTTL = 7 * 24 * time.Hour
)

type Workspace struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Slug string `json:"slug"`
	Role string `json:"role"`
}

type Member struct {
	UserID string `json:"user_id"`
	Name   string `json:"name"`
	Email  string `json:"email"`
	Role   string `json:"role"`
}

type Invitation struct {
	ID          string `json:"id"`
	WorkspaceID string `json:"-"`
	Workspace   string `json:"workspace"`
	Email       string `json:"email"`
	Role        string `json:"role"`
	MaxUses     int    `json:"max_uses"`
	UseCount    int    `json:"use_count"`
	ExpiresAt   int64  `json:"expires_at"`
}

// CreateWorkspace membuat alamat singkat dari nama, dengan akhiran acak jika sudah dipakai.
// Aman diulang: permintaan ganda dengan ID yang sama mengembalikan data yang sama.
func (s *Store) CreateWorkspace(ctx context.Context, userID, id, name string) (Workspace, error) {
	base := slugify(name)
	slug := base
	for range 5 {
		w, err := s.insertWorkspace(ctx, userID, id, name, slug)
		if !isUnique(err) {
			return w, err
		}
		var one int
		err = s.row(ctx, "SELECT 1 FROM workspaces WHERE id = ?", id).Scan(&one)
		if err == nil {
			w, err := s.Workspace(ctx, userID, id)
			if err != nil || w.Name != name || w.Role != RoleAdmin {
				return Workspace{}, ErrConflict
			}
			return w, nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return Workspace{}, err
		}
		slug = base + "-" + strings.ToLower(rand.Text()[:5])
	}
	return Workspace{}, ErrConflict
}

// slugify menghasilkan 3-34 karakter a-z, 0-9, dan tanda hubung.
func slugify(name string) string {
	var b strings.Builder
	for _, r := range norm.NFKD.String(strings.ToLower(name)) {
		switch {
		case r >= 'a' && r <= 'z' || r >= '0' && r <= '9':
			b.WriteRune(r)
		case unicode.Is(unicode.Mn, r): // tanda aksen: é menjadi e
		case b.Len() > 0 && !strings.HasSuffix(b.String(), "-"):
			b.WriteByte('-')
		}
		if b.Len() >= 34 {
			break
		}
	}
	s := strings.Trim(b.String(), "-")
	if s == "" {
		return "tim"
	}
	if len(s) < 3 {
		return "tim-" + s
	}
	return s
}

func (s *Store) insertWorkspace(ctx context.Context, userID, id, name, slug string) (Workspace, error) {
	err := s.tx(ctx, func(c conn) error {
		if _, err := c.exec(ctx, "INSERT INTO workspaces (id, name, slug, created_at) VALUES (?, ?, ?, ?)", id, name, slug, now()); err != nil {
			return err
		}
		_, err := c.exec(ctx, "INSERT INTO workspace_members (workspace_id, user_id, role) VALUES (?, ?, ?)", id, userID, RoleAdmin)
		return err
	})
	return Workspace{ID: id, Name: name, Slug: slug, Role: RoleAdmin}, err
}

func (s *Store) Workspaces(ctx context.Context, userID string) ([]Workspace, error) {
	rows, err := s.rows(ctx, `SELECT w.id, w.name, w.slug, m.role FROM workspaces w
		JOIN workspace_members m ON m.workspace_id = w.id WHERE m.user_id = ? ORDER BY w.name, w.id`, userID)
	return collect(rows, err, func(r *sql.Rows, w *Workspace) error { return r.Scan(&w.ID, &w.Name, &w.Slug, &w.Role) })
}

// Workspace mengembalikan ErrNotFound untuk yang bukan anggota, agar keberadaannya tidak terungkap.
func (s *Store) Workspace(ctx context.Context, userID, id string) (w Workspace, err error) {
	err = s.row(ctx, `SELECT w.id, w.name, w.slug, m.role FROM workspaces w
		JOIN workspace_members m ON m.workspace_id = w.id WHERE w.id = ? AND m.user_id = ?`, id, userID).
		Scan(&w.ID, &w.Name, &w.Slug, &w.Role)
	return w, notFound(err)
}

// UpdateWorkspace mengubah nama dan alamat singkat.
func (s *Store) UpdateWorkspace(ctx context.Context, actorID, id, name, slug string) error {
	err := s.tx(ctx, func(c conn) error {
		if err := c.lock(ctx, "workspaces", id); err != nil {
			return err
		}
		role, err := roleOf(ctx, c, id, actorID)
		if err != nil {
			return err
		}
		if role != RoleAdmin {
			return ErrForbidden
		}
		_, err = c.exec(ctx, "UPDATE workspaces SET name = ?, slug = ? WHERE id = ?", name, slug, id)
		return err
	})
	if isUnique(err) {
		return InvalidError("Alamat itu sudah dipakai.")
	}
	return err
}

func (s *Store) Members(ctx context.Context, workspaceID string) ([]Member, error) {
	rows, err := s.rows(ctx, `SELECT u.id, u.name, u.email, m.role FROM workspace_members m
		JOIN users u ON u.id = m.user_id WHERE m.workspace_id = ? ORDER BY u.name, u.id`, workspaceID)
	return collect(rows, err, func(r *sql.Rows, m *Member) error { return r.Scan(&m.UserID, &m.Name, &m.Email, &m.Role) })
}

func roleOf(ctx context.Context, c conn, workspaceID, userID string) (role string, err error) {
	err = c.row(ctx, "SELECT role FROM workspace_members WHERE workspace_id = ? AND user_id = ?", workspaceID, userID).Scan(&role)
	return role, notFound(err)
}

// SetMember mengubah role, atau mengeluarkan anggota jika role kosong. Hak akses
// diperiksa ulang setelah workspace dikunci, sebab bisa berubah di saat yang sama.
func (s *Store) SetMember(ctx context.Context, actorID, workspaceID, targetID, role string) error {
	return s.tx(ctx, func(c conn) error {
		if err := c.lock(ctx, "workspaces", workspaceID); err != nil {
			return err
		}
		actorRole, err := roleOf(ctx, c, workspaceID, actorID)
		if err != nil {
			return err
		}
		leaving := role == "" && actorID == targetID
		if actorRole != RoleAdmin && !leaving {
			return ErrForbidden
		}
		current, err := roleOf(ctx, c, workspaceID, targetID)
		if err != nil {
			return err
		}
		if current == role {
			return nil
		}
		if current == RoleAdmin {
			var admins int
			if err := c.row(ctx, "SELECT COUNT(*) FROM workspace_members WHERE workspace_id = ? AND role = ?", workspaceID, RoleAdmin).Scan(&admins); err != nil {
				return err
			}
			if admins < 2 {
				return ErrLastAdmin
			}
			// Tautan undangan milik admin yang dicabut tidak boleh tetap berlaku.
			if _, err := c.exec(ctx, "UPDATE invitations SET revoked_at = ? WHERE workspace_id = ? AND created_by = ? AND revoked_at IS NULL", now(), workspaceID, targetID); err != nil {
				return err
			}
		}
		if actorID != targetID && rank(role) < rank(current) {
			// Tautan bersama dan undangan lama untuk orang ini bisa mengembalikan akses yang baru dicabut.
			if _, err := c.exec(ctx, `UPDATE invitations SET revoked_at = ? WHERE workspace_id = ? AND revoked_at IS NULL
				AND (email = '' OR email = (SELECT email FROM users WHERE id = ?))`, now(), workspaceID, targetID); err != nil {
				return err
			}
		}
		if role == "" {
			// Akses proyek dan penugasan ikut dihapus, agar tidak hidup lagi jika orangnya diundang ulang.
			if _, err := c.exec(ctx, "DELETE FROM project_members WHERE user_id = ? AND project_id IN (SELECT id FROM projects WHERE workspace_id = ?)", targetID, workspaceID); err != nil {
				return err
			}
			if _, err := c.exec(ctx, "DELETE FROM issue_assignees WHERE user_id = ? AND issue_id IN (SELECT i.id FROM issues i JOIN projects p ON p.id = i.project_id WHERE p.workspace_id = ?)", targetID, workspaceID); err != nil {
				return err
			}
			const inside = " AND project_id IN (SELECT id FROM projects WHERE workspace_id = ?)"
			if _, err := c.exec(ctx, "UPDATE modules SET lead_id = NULL WHERE lead_id = ?"+inside, targetID, workspaceID); err != nil {
				return err
			}
			if _, err := c.exec(ctx, "DELETE FROM module_members WHERE user_id = ? AND module_id IN (SELECT m.id FROM modules m JOIN projects p ON p.id = m.project_id WHERE p.workspace_id = ?)", targetID, workspaceID); err != nil {
				return err
			}
			_, err = c.exec(ctx, "DELETE FROM workspace_members WHERE workspace_id = ? AND user_id = ?", workspaceID, targetID)
		} else {
			_, err = c.exec(ctx, "UPDATE workspace_members SET role = ? WHERE workspace_id = ? AND user_id = ?", role, workspaceID, targetID)
		}
		return err
	})
}

// CreateInvitation mengembalikan token hanya untuk tautan bersama. Untuk undangan
// email, token baru dibuat ketika emailnya dikirim.
func (s *Store) CreateInvitation(ctx context.Context, actorID string, inv Invitation, english bool) (Invitation, string, error) {
	token, hash := auth.NewToken()
	inv.ID, inv.ExpiresAt = NewID(), now()+InviteTTL.Milliseconds()
	err := s.tx(ctx, func(c conn) error {
		if err := c.lock(ctx, "workspaces", inv.WorkspaceID); err != nil {
			return err
		}
		role, err := roleOf(ctx, c, inv.WorkspaceID, actorID)
		if err != nil {
			return err
		}
		if role != RoleAdmin {
			return ErrForbidden
		}
		if inv.Email != "" {
			if _, err := c.exec(ctx, "UPDATE invitations SET revoked_at = ? WHERE workspace_id = ? AND email = ? AND revoked_at IS NULL", now(), inv.WorkspaceID, inv.Email); err != nil {
				return err
			}
		}
		if _, err := c.exec(ctx, `INSERT INTO invitations (id, workspace_id, email, role, token_hash, created_by, max_uses, expires_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, inv.ID, inv.WorkspaceID, inv.Email, inv.Role, hash, actorID, inv.MaxUses, inv.ExpiresAt); err != nil {
			return err
		}
		if inv.Email != "" {
			return enqueue(ctx, c, JobEmail, EmailJob{Kind: "invite", Email: inv.Email, InvitationID: inv.ID, English: english}, 0)
		}
		return nil
	})
	if inv.Email != "" {
		token = ""
	}
	return inv, token, err
}

const inviteSelect = `SELECT i.id, i.workspace_id, w.name, i.email, i.role, i.max_uses, i.use_count, i.expires_at
	FROM invitations i JOIN workspaces w ON w.id = i.workspace_id
	WHERE i.revoked_at IS NULL AND i.use_count < i.max_uses AND i.expires_at > ?`

func (i *Invitation) fields() []any {
	return []any{&i.ID, &i.WorkspaceID, &i.Workspace, &i.Email, &i.Role, &i.MaxUses, &i.UseCount, &i.ExpiresAt}
}

func (s *Store) Invitations(ctx context.Context, workspaceID string) ([]Invitation, error) {
	rows, err := s.rows(ctx, inviteSelect+" AND i.workspace_id = ? ORDER BY i.id DESC", now(), workspaceID)
	return collect(rows, err, func(r *sql.Rows, i *Invitation) error { return r.Scan(i.fields()...) })
}

func (s *Store) InvitationByToken(ctx context.Context, token string) (inv Invitation, err error) {
	return invitationByToken(ctx, s.conn, token)
}

func invitationByToken(ctx context.Context, c conn, token string) (inv Invitation, err error) {
	err = c.row(ctx, inviteSelect+" AND i.token_hash = ?", now(), auth.HashToken(token)).Scan(inv.fields()...)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrInvalidToken
	}
	return inv, err
}

func (s *Store) RevokeInvitation(ctx context.Context, actorID, workspaceID, id string) error {
	return s.tx(ctx, func(c conn) error {
		if err := c.lock(ctx, "workspaces", workspaceID); err != nil {
			return err
		}
		role, err := roleOf(ctx, c, workspaceID, actorID)
		if err != nil {
			return err
		}
		if role != RoleAdmin {
			return ErrForbidden
		}
		n, err := c.exec(ctx, "UPDATE invitations SET revoked_at = ? WHERE id = ? AND workspace_id = ? AND revoked_at IS NULL", now(), id, workspaceID)
		if err == nil && n == 0 {
			return ErrNotFound
		}
		return err
	})
}

// RenewInvitationToken dipakai saat email undangan dikirim (atau dikirim ulang).
func (s *Store) RenewInvitationToken(ctx context.Context, id string) (inv Invitation, token string, err error) {
	token, hash := auth.NewToken()
	n, err := s.exec(ctx, "UPDATE invitations SET token_hash = ? WHERE id = ? AND revoked_at IS NULL AND use_count < max_uses", hash, id)
	if err == nil && n == 0 {
		err = ErrInvalidToken
	}
	if err != nil {
		return inv, "", err
	}
	inv, err = s.InvitationByToken(ctx, token)
	return inv, token, err
}

// AcceptInvitation menjaga kuota tautan tetap tepat walau dibuka banyak orang sekaligus.
func (s *Store) AcceptInvitation(ctx context.Context, u User, token string) (workspaceID string, err error) {
	err = s.tx(ctx, func(c conn) error {
		inv, err := invitationByToken(ctx, c, token)
		if err != nil {
			return err
		}
		if inv.Email != "" && inv.Email != u.Email {
			return ErrForbidden
		}
		workspaceID = inv.WorkspaceID
		if err := c.lock(ctx, "workspaces", workspaceID); err != nil {
			return err
		}
		if _, err := roleOf(ctx, c, workspaceID, u.ID); err == nil {
			return nil // sudah menjadi anggota: kuota tidak dipakai
		} else if !errors.Is(err, ErrNotFound) {
			return err
		}
		t := now()
		n, err := c.exec(ctx, `UPDATE invitations SET use_count = use_count + 1
			WHERE id = ? AND token_hash = ? AND revoked_at IS NULL AND expires_at > ? AND use_count < max_uses`, inv.ID, auth.HashToken(token), t)
		if err != nil {
			return err
		}
		if n != 1 {
			return ErrInvalidToken
		}
		_, err = c.exec(ctx, "INSERT INTO workspace_members (workspace_id, user_id, role) VALUES (?, ?, ?)", workspaceID, u.ID, inv.Role)
		return err
	})
	return workspaceID, err
}

func collect[T any](rows *sql.Rows, err error, scan func(*sql.Rows, *T) error) ([]T, error) {
	out := []T{}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var v T
		if err := scan(rows, &v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
