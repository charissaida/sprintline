package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
)

const (
	AccessPublic  = "public"
	AccessPrivate = "private"

	maxPages = 500
	maxViews = 50 // per orang di satu proyek
)

// PageInfo adalah halaman tanpa isinya, untuk daftar.
type PageInfo struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	Locked    bool    `json:"locked"`
	Access    string  `json:"access"`
	Version   int     `json:"version"`
	CreatedBy *string `json:"created_by"`
	Creator   string  `json:"creator"`
	UpdatedAt int64   `json:"updated_at"`
}

type Page struct {
	PageInfo
	Body     string   `json:"body"`
	Notified []string `json:"-"`
}

type PageFields struct {
	Name   Opt[string] `json:"name"`
	Body   Opt[string] `json:"body"`
	Locked Opt[bool]   `json:"locked"`
	Access Opt[string] `json:"access"`
}

const (
	pageColumns = "x.id, x.name, x.is_locked, x.access_type, x.version, x.created_by, COALESCE(u.name, ''), x.updated_at"
	pageFrom    = " FROM pages x LEFT JOIN users u ON u.id = x.created_by WHERE x.project_id = ? AND " + visible
	// visible berlaku untuk halaman dan tampilan. Milik pribadi tidak terlihat orang lain, termasuk admin.
	visible = "(x.access_type = 'public' OR x.created_by = ?)"
)

func (v *PageInfo) fields() []any {
	return []any{&v.ID, &v.Name, &v.Locked, &v.Access, &v.Version, &v.CreatedBy, &v.Creator, &v.UpdatedAt}
}

func (s *Store) Pages(ctx context.Context, userID, projectID string) ([]PageInfo, error) {
	if _, err := s.Project(ctx, userID, projectID); err != nil {
		return nil, err
	}
	rows, err := s.rows(ctx, "SELECT "+pageColumns+pageFrom+" ORDER BY x.updated_at DESC, x.id DESC", projectID, userID)
	return collect(rows, err, func(r *sql.Rows, v *PageInfo) error { return r.Scan(v.fields()...) })
}

func pageByID(ctx context.Context, c conn, userID, projectID, id string) (v Page, err error) {
	err = c.row(ctx, "SELECT "+pageColumns+", x.body_html"+pageFrom+" AND x.id = ?", projectID, userID, id).Scan(append(v.fields(), &v.Body)...)
	return v, notFound(err)
}

func (s *Store) Page(ctx context.Context, userID, projectID, id string) (Page, error) {
	if _, err := s.Project(ctx, userID, projectID); err != nil {
		return Page{}, err
	}
	return pageByID(ctx, s.conn, userID, projectID, id)
}

func (s *Store) CreatePage(ctx context.Context, userID, projectID, id, name, access string) (out Page, err error) {
	err = s.inProject(ctx, userID, projectID, RoleMember, func(c conn, _ Project) error {
		if out, err = pageByID(ctx, c, userID, projectID, id); err == nil {
			if out.CreatedBy == nil || *out.CreatedBy != userID {
				return ErrConflict
			}
			return nil // pengiriman ulang
		} else if !errors.Is(err, ErrNotFound) {
			return err
		}
		if err := room(ctx, c, "pages", projectID, maxPages, InvalidError("Satu proyek maksimal memiliki 500 halaman.")); err != nil {
			return err
		}
		t := now()
		if _, err := c.exec(ctx, "INSERT INTO pages (id, project_id, name, access_type, created_by, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?)",
			id, projectID, name, access, userID, t, t); err != nil {
			return err
		}
		out, err = pageByID(ctx, c, userID, projectID, id)
		return err
	})
	if isUnique(err) { // ID dipakai proyek lain, atau halaman pribadi orang lain
		err = ErrConflict
	}
	if err != nil {
		return Page{}, err
	}
	return out, nil
}

// UpdatePage mengizinkan semua anggota mengubah isi. Mengunci hanya untuk pembuat dan admin,
// dan hanya pembuatnya yang menentukan siapa yang dapat melihat.
func (s *Store) UpdatePage(ctx context.Context, userID, projectID, id string, version int, f PageFields) (out Page, err error) {
	err = s.inProject(ctx, userID, projectID, RoleMember, func(c conn, p Project) error {
		cur, err := pageByID(ctx, c, userID, projectID, id)
		if err != nil {
			return err
		}
		owner := cur.CreatedBy != nil && *cur.CreatedBy == userID
		if f.Access.Set && !owner || f.Locked.Set && !owner && p.Role != RoleAdmin {
			return ErrForbidden
		}
		if cur.Version != version {
			return ErrStale
		}
		set, args := []string{"version = version + 1"}, []any{}
		add := func(column string, v any) { // column selalu konstanta di bawah ini
			set = append(set, column+" = ?")
			args = append(args, v)
		}
		if f.Name.Set || f.Body.Set {
			if cur.Locked {
				return InvalidError("Halaman ini terkunci. Buka kuncinya sebelum mengubah.")
			}
			add("updated_at", now())
		}
		if f.Name.Set {
			add("name", *f.Name.Value)
		}
		if f.Body.Set {
			add("body_html", *f.Body.Value)
		}
		if f.Locked.Set {
			add("is_locked", Flag(*f.Locked.Value))
		}
		if f.Access.Set {
			add("access_type", *f.Access.Value)
		}
		if _, err := c.exec(ctx, "UPDATE pages SET "+strings.Join(set, ", ")+" WHERE id = ?", append(args, id)...); err != nil {
			return err
		}
		if out, err = pageByID(ctx, c, userID, projectID, id); err != nil {
			return err
		}
		if out.Access == AccessPrivate {
			return nil
		}
		// Sebutan di halaman pribadi baru dikabarkan saat halamannya dibagikan.
		var before []string
		if cur.Access == AccessPublic {
			before = mentions(cur.Body)
		}
		var n notice
		n.add(NoteMention, added(before, mentions(out.Body)))
		out.Notified, err = n.send(ctx, c, p, userID, target{page: id})
		return err
	})
	return out, err
}

func (s *Store) DeletePage(ctx context.Context, userID, projectID, id string) error {
	return s.inProject(ctx, userID, projectID, RoleMember, func(c conn, p Project) error {
		cur, err := pageByID(ctx, c, userID, projectID, id)
		if err != nil {
			return err
		}
		if p.Role != RoleAdmin && (cur.CreatedBy == nil || *cur.CreatedBy != userID) {
			return ErrForbidden
		}
		_, err = c.exec(ctx, "DELETE FROM pages WHERE id = ?", id)
		return err
	})
}

// View adalah tampilan tersimpan. Filters sudah diperiksa di lapisan API dan hanya dipakai
// oleh browser, tidak pernah menjadi bagian dari SQL.
type View struct {
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Layout    string          `json:"layout"`
	Filters   json.RawMessage `json:"filters"`
	Access    string          `json:"access"`
	CreatedBy *string         `json:"created_by"`
}

func views(ctx context.Context, c conn, userID, projectID string) ([]View, error) {
	rows, err := c.rows(ctx, "SELECT x.id, x.name, x.layout, x.filters_json, x.access_type, x.created_by FROM views x WHERE x.project_id = ? AND "+visible+" ORDER BY x.name, x.id", projectID, userID)
	return collect(rows, err, func(r *sql.Rows, v *View) error {
		var filters string
		err := r.Scan(&v.ID, &v.Name, &v.Layout, &filters, &v.Access, &v.CreatedBy)
		v.Filters = json.RawMessage(filters)
		return err
	})
}

// changeView memeriksa hak atas satu tampilan: pembuatnya, atau admin untuk yang dibagikan.
func changeView(ctx context.Context, c conn, p Project, userID, id string) error {
	var owner sql.NullString
	if err := c.row(ctx, "SELECT x.created_by FROM views x WHERE x.id = ? AND x.project_id = ? AND "+visible, id, p.ID, userID).Scan(&owner); err != nil {
		return notFound(err)
	}
	if owner.String != userID && p.Role != RoleAdmin {
		return ErrForbidden
	}
	return nil
}

// SaveView membuat atau mengubah tampilan. Tamu hanya dapat menyimpan untuk dirinya sendiri.
func (s *Store) SaveView(ctx context.Context, userID, projectID string, v View) (id string, err error) {
	err = s.inProject(ctx, userID, projectID, RoleGuest, func(c conn, p Project) error {
		if v.Access == AccessPublic && p.Role == RoleGuest {
			return ErrForbidden
		}
		if v.ID != "" {
			if err := changeView(ctx, c, p, userID, v.ID); err != nil {
				return err
			}
			// Admin tidak dapat menjadikan milik orang lain pribadi, karena ia sendiri lalu tidak melihatnya.
			_, err := c.exec(ctx, "UPDATE views SET name = ?, layout = ?, filters_json = ?, access_type = CASE WHEN created_by = ? THEN ? ELSE access_type END WHERE id = ?",
				v.Name, v.Layout, string(v.Filters), userID, v.Access, v.ID)
			return err
		}
		var n int
		if err := c.row(ctx, "SELECT COUNT(*) FROM views WHERE project_id = ? AND created_by = ?", projectID, userID).Scan(&n); err != nil {
			return err
		}
		if n >= maxViews {
			return InvalidError("Anda sudah menyimpan 50 tampilan di proyek ini. Hapus yang tidak dipakai.")
		}
		v.ID = NewID()
		_, err := c.exec(ctx, "INSERT INTO views (id, project_id, name, layout, filters_json, access_type, created_by) VALUES (?, ?, ?, ?, ?, ?, ?)",
			v.ID, projectID, v.Name, v.Layout, string(v.Filters), v.Access, userID)
		return err
	})
	return v.ID, err
}

func (s *Store) DeleteView(ctx context.Context, userID, projectID, id string) error {
	return s.inProject(ctx, userID, projectID, RoleGuest, func(c conn, p Project) error {
		if err := changeView(ctx, c, p, userID, id); err != nil {
			return err
		}
		_, err := c.exec(ctx, "DELETE FROM views WHERE id = ?", id)
		return err
	})
}
