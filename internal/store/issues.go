package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
)

type Issue struct {
	ID        string   `json:"id"`
	Number    int      `json:"number"`
	Title     string   `json:"title"`
	StateID   string   `json:"state_id"`
	Priority  string   `json:"priority"`
	Estimate  *int     `json:"estimate"`
	SortOrder float64  `json:"sort_order"`
	ParentID  *string  `json:"parent_id"`
	StartDate *string  `json:"start_date"`
	DueDate   *string  `json:"due_date"`
	CycleID   *string  `json:"cycle_id"`
	ModuleID  *string  `json:"module_id"`
	DoneAt    *int64   `json:"completed_at"`
	Assignees []string `json:"assignees"`
	Labels    []string `json:"labels"`
	Version   int      `json:"version"`
	CreatedBy *string  `json:"created_by"`
	CreatedAt int64    `json:"created_at"`
	UpdatedAt int64    `json:"updated_at"`
}

type IssueDetail struct {
	Issue
	Description string   `json:"description"`
	Notified    []string `json:"-"`
	Parent      *int     `json:"-"` // nomor tugas induk, hanya diisi saat ekspor
}

// Opt membedakan "tidak dikirim" (Set=false) dari "dikosongkan" (Value=nil).
type Opt[T any] struct {
	Set   bool
	Value *T
}

func (o *Opt[T]) UnmarshalJSON(b []byte) error {
	o.Set = true
	return json.Unmarshal(b, &o.Value)
}

type IssueFields struct {
	Title       Opt[string]   `json:"title"`
	Description Opt[string]   `json:"description"`
	StateID     Opt[string]   `json:"state_id"`
	Priority    Opt[string]   `json:"priority"`
	Estimate    Opt[int]      `json:"estimate"`
	ParentID    Opt[string]   `json:"parent_id"`
	StartDate   Opt[string]   `json:"start_date"`
	DueDate     Opt[string]   `json:"due_date"`
	CycleID     Opt[string]   `json:"cycle_id"`
	ModuleID    Opt[string]   `json:"module_id"`
	Assignees   Opt[[]string] `json:"assignees"`
	Labels      Opt[[]string] `json:"labels"`
}

const (
	issueColumns = `i.id, i.sequence_id, i.title, i.state_id, i.priority, i.estimate_point, i.sort_order, i.parent_id,
		i.start_date, i.target_date, i.cycle_id, i.module_id, i.completed_at, i.version, i.created_by, i.created_at, i.updated_at`
	sortGap = 1024.0
)

func (v *Issue) fields() []any {
	return []any{&v.ID, &v.Number, &v.Title, &v.StateID, &v.Priority, &v.Estimate, &v.SortOrder, &v.ParentID,
		&v.StartDate, &v.DueDate, &v.CycleID, &v.ModuleID, &v.DoneAt, &v.Version, &v.CreatedBy, &v.CreatedAt, &v.UpdatedAt}
}

// Issues mengembalikan satu halaman, diurutkan menurut nomor. after adalah nomor terakhir halaman sebelumnya.
func (s *Store) Issues(ctx context.Context, userID, projectID string, after, limit int) ([]Issue, error) {
	if _, err := s.Project(ctx, userID, projectID); err != nil {
		return nil, err
	}
	rows, err := s.rows(ctx, "SELECT "+issueColumns+" FROM issues i WHERE i.project_id = ? AND i.sequence_id > ? ORDER BY i.sequence_id LIMIT ?", projectID, after, limit)
	list, err := collect(rows, err, func(r *sql.Rows, v *Issue) error { return r.Scan(v.fields()...) })
	if err != nil || len(list) == 0 {
		return list, err
	}
	last := list[len(list)-1].Number
	return list, attach(ctx, s.conn, list, "i.project_id = ? AND i.sequence_id > ? AND i.sequence_id <= ?", projectID, after, last)
}

// attach mengisi penanggung jawab dan label. Orang yang sudah keluar dari workspace tidak ditampilkan.
func attach(ctx context.Context, c conn, list []Issue, where string, args ...any) error {
	at := map[string]*Issue{}
	for i := range list {
		list[i].Assignees, list[i].Labels = []string{}, []string{}
		at[list[i].ID] = &list[i]
	}
	type pair struct{ issue, other string }
	read := func(q string) ([]pair, error) {
		rows, err := c.rows(ctx, q, args...)
		return collect(rows, err, func(r *sql.Rows, p *pair) error { return r.Scan(&p.issue, &p.other) })
	}
	people, err := read(`SELECT a.issue_id, a.user_id FROM issue_assignees a JOIN issues i ON i.id = a.issue_id
		JOIN projects p ON p.id = i.project_id JOIN workspace_members w ON w.workspace_id = p.workspace_id AND w.user_id = a.user_id
		WHERE ` + where + " ORDER BY a.user_id")
	if err != nil {
		return err
	}
	labels, err := read("SELECT l.issue_id, l.label_id FROM issue_labels l JOIN issues i ON i.id = l.issue_id WHERE " + where + " ORDER BY l.label_id")
	if err != nil {
		return err
	}
	for _, p := range people {
		if v := at[p.issue]; v != nil {
			v.Assignees = append(v.Assignees, p.other)
		}
	}
	for _, p := range labels {
		if v := at[p.issue]; v != nil {
			v.Labels = append(v.Labels, p.other)
		}
	}
	return nil
}

func (s *Store) IssueByNumber(ctx context.Context, userID, projectID string, number int) (IssueDetail, error) {
	if _, err := s.Project(ctx, userID, projectID); err != nil {
		return IssueDetail{}, err
	}
	return issueWhere(ctx, s.conn, "i.project_id = ? AND i.sequence_id = ?", projectID, number)
}

func issueWhere(ctx context.Context, c conn, where string, args ...any) (d IssueDetail, err error) {
	err = c.row(ctx, "SELECT "+issueColumns+", i.description FROM issues i WHERE "+where, args...).Scan(append(d.fields(), &d.Description)...)
	if err != nil {
		return d, notFound(err)
	}
	list := []Issue{d.Issue}
	err = attach(ctx, c, list, where, args...)
	d.Issue = list[0]
	return d, err
}

func issueByID(ctx context.Context, c conn, projectID, id string) (IssueDetail, error) {
	return issueWhere(ctx, c, "i.project_id = ? AND i.id = ?", projectID, id)
}

// check memastikan semua ID yang dirujuk milik proyek yang sama.
func (f *IssueFields) check(ctx context.Context, c conn, p Project, issueID string) error {
	exists := func(q string, args ...any) error {
		var one int
		err := c.row(ctx, q, args...).Scan(&one)
		if errors.Is(err, sql.ErrNoRows) {
			return InvalidError("Data yang dipilih sudah tidak ada. Muat ulang halaman.")
		}
		return err
	}
	if v := f.StateID.Value; v != nil {
		if err := exists("SELECT 1 FROM states WHERE id = ? AND project_id = ?", *v, p.ID); err != nil {
			return err
		}
	}
	if v := f.CycleID.Value; v != nil {
		if err := exists("SELECT 1 FROM cycles WHERE id = ? AND project_id = ?", *v, p.ID); err != nil {
			return err
		}
	}
	if v := f.ModuleID.Value; v != nil {
		if err := exists("SELECT 1 FROM modules WHERE id = ? AND project_id = ?", *v, p.ID); err != nil {
			return err
		}
	}
	if v := f.Labels.Value; v != nil {
		*v = unique(*v)
		for _, id := range *v {
			if err := exists("SELECT 1 FROM labels WHERE id = ? AND project_id = ?", id, p.ID); err != nil {
				return err
			}
		}
	}
	if v := f.Assignees.Value; v != nil {
		*v = unique(*v)
		if err := haveAccess(ctx, c, p, *v, InvalidError("Penanggung jawab harus memiliki akses ke proyek.")); err != nil {
			return err
		}
	}
	if v := f.ParentID.Value; v != nil {
		// Telusuri ke atas. Proyek terkunci, jadi dua perubahan bersamaan tidak bisa membentuk lingkaran.
		for id, depth := *v, 0; id != ""; depth++ {
			if id == issueID || depth > 50 {
				return InvalidError("Tugas induk tidak boleh berada di bawah tugas ini.")
			}
			var up sql.NullString
			err := c.row(ctx, "SELECT parent_id FROM issues WHERE id = ? AND project_id = ?", id, p.ID).Scan(&up)
			if errors.Is(err, sql.ErrNoRows) {
				return InvalidError("Tugas induk tidak ditemukan di proyek ini.")
			}
			if err != nil {
				return err
			}
			id = up.String
		}
	}
	return nil
}

func (f *IssueFields) saveLinks(ctx context.Context, c conn, issueID string) error {
	replace := func(o Opt[[]string], del, ins string) error {
		if !o.Set {
			return nil
		}
		if _, err := c.exec(ctx, del, issueID); err != nil || o.Value == nil {
			return err
		}
		for _, id := range *o.Value {
			if _, err := c.exec(ctx, ins, issueID, id); err != nil {
				return err
			}
		}
		return nil
	}
	if err := replace(f.Assignees, "DELETE FROM issue_assignees WHERE issue_id = ?", "INSERT INTO issue_assignees (issue_id, user_id) VALUES (?, ?)"); err != nil {
		return err
	}
	return replace(f.Labels, "DELETE FROM issue_labels WHERE issue_id = ?", "INSERT INTO issue_labels (issue_id, label_id) VALUES (?, ?)")
}

func columnEnd(ctx context.Context, c conn, stateID string) (v float64, err error) {
	err = c.row(ctx, "SELECT COALESCE(MAX(sort_order), 0) FROM issues WHERE state_id = ?", stateID).Scan(&v)
	return v + sortGap, err
}

// insertIssue menyimpan satu tugas baru. Proyeknya harus sudah terkunci.
func insertIssue(ctx context.Context, c conn, p Project, userID, id string, f IssueFields) error {
	if err := f.check(ctx, c, p, id); err != nil {
		return err
	}
	if f.StateID.Value == nil {
		var first string
		if err := c.row(ctx, `SELECT id FROM states WHERE project_id = ? ORDER BY CASE group_type WHEN 'unstarted' THEN 0 ELSE 1 END, sequence, id LIMIT 1`, p.ID).Scan(&first); err != nil {
			return err
		}
		f.StateID.Value = &first
	}
	order, err := columnEnd(ctx, c, *f.StateID.Value)
	if err != nil {
		return err
	}
	var next int
	if err := c.row(ctx, "UPDATE projects SET next_issue_number = next_issue_number + 1 WHERE id = ? RETURNING next_issue_number", p.ID).Scan(&next); err != nil {
		return err
	}
	description, priority := "", "none"
	if f.Description.Value != nil {
		description = *f.Description.Value
	}
	if f.Priority.Value != nil {
		priority = *f.Priority.Value
	}
	t := now()
	if _, err := c.exec(ctx, `INSERT INTO issues (id, project_id, sequence_id, title, description, state_id, priority, estimate_point, sort_order,
		parent_id, start_date, target_date, cycle_id, module_id, created_by, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, p.ID, next-1, *f.Title.Value, description, *f.StateID.Value, priority, f.Estimate.Value, order,
		f.ParentID.Value, f.StartDate.Value, f.DueDate.Value, f.CycleID.Value, f.ModuleID.Value, userID, t, t); err != nil {
		return err
	}
	if err := stampDone(ctx, c, "id = ?", id); err != nil {
		return err
	}
	return f.saveLinks(ctx, c, id)
}

func (s *Store) CreateIssue(ctx context.Context, userID, projectID, id string, f IssueFields) (out IssueDetail, err error) {
	err = s.inProject(ctx, userID, projectID, RoleMember, func(c conn, p Project) error {
		if out, err = issueByID(ctx, c, projectID, id); err == nil {
			if out.CreatedBy == nil || *out.CreatedBy != userID {
				return ErrConflict
			}
			return nil // pengiriman ulang
		} else if !errors.Is(err, ErrNotFound) {
			return err
		}
		if err := insertIssue(ctx, c, p, userID, id, f); err != nil {
			return err
		}
		if out, err = issueByID(ctx, c, projectID, id); err != nil {
			return err
		}
		out.Notified, err = notifyIssue(ctx, c, p, userID, IssueDetail{}, out)
		return err
	})
	if isUnique(err) { // ID dipakai tugas di proyek lain
		err = ErrConflict
	}
	return out, err
}

// ErrStale berarti data sudah diubah orang lain sejak terakhir dibaca.
var ErrStale = errors.New("versi sudah berubah")

func (s *Store) UpdateIssue(ctx context.Context, userID, projectID, id string, version int, f IssueFields) (out IssueDetail, err error) {
	err = s.inProject(ctx, userID, projectID, RoleMember, func(c conn, p Project) error {
		cur, err := issueByID(ctx, c, projectID, id)
		if err != nil {
			return err
		}
		if cur.Version != version {
			return ErrStale
		}
		if err := f.check(ctx, c, p, id); err != nil {
			return err
		}
		start, due := cur.StartDate, cur.DueDate
		if f.StartDate.Set {
			start = f.StartDate.Value
		}
		if f.DueDate.Set {
			due = f.DueDate.Value
		}
		if start != nil && due != nil && *start > *due {
			return InvalidError("Tanggal mulai tidak boleh melewati tenggat.")
		}
		set, args := []string{"version = version + 1", "updated_at = ?"}, []any{now()}
		add := func(column string, v any) { // column selalu konstanta di bawah ini
			set = append(set, column+" = ?")
			args = append(args, v)
		}
		if f.Title.Set {
			add("title", *f.Title.Value)
		}
		if f.Description.Set {
			add("description", *f.Description.Value)
		}
		if f.Priority.Set {
			add("priority", *f.Priority.Value)
		}
		if f.Estimate.Set {
			add("estimate_point", f.Estimate.Value)
		}
		if f.ParentID.Set {
			add("parent_id", f.ParentID.Value)
		}
		if f.StartDate.Set {
			add("start_date", f.StartDate.Value)
		}
		if f.DueDate.Set {
			add("target_date", f.DueDate.Value)
		}
		if f.CycleID.Set {
			add("cycle_id", f.CycleID.Value)
		}
		if f.ModuleID.Set {
			add("module_id", f.ModuleID.Value)
		}
		if f.StateID.Set && *f.StateID.Value != cur.StateID {
			order, err := columnEnd(ctx, c, *f.StateID.Value)
			if err != nil {
				return err
			}
			add("state_id", *f.StateID.Value)
			add("sort_order", order)
		}
		if _, err := c.exec(ctx, "UPDATE issues SET "+strings.Join(set, ", ")+" WHERE id = ?", append(args, id)...); err != nil {
			return err
		}
		if err := stampDone(ctx, c, "id = ?", id); err != nil {
			return err
		}
		if err := f.saveLinks(ctx, c, id); err != nil {
			return err
		}
		if out, err = issueByID(ctx, c, projectID, id); err != nil {
			return err
		}
		if err := recordChanges(ctx, c, userID, cur, out); err != nil {
			return err
		}
		out.Notified, err = notifyIssue(ctx, c, p, userID, cur, out)
		return err
	})
	return out, err
}

// MoveIssue menaruh tugas sebelum beforeID, atau di akhir kolom jika kosong. Posisi bersifat
// relatif terhadap keadaan terbaru, jadi tidak memerlukan pemeriksaan versi. changed berisi
// semua tugas yang urutannya berubah.
func (s *Store) MoveIssue(ctx context.Context, userID, projectID, id, stateID, beforeID string) (changed []Issue, err error) {
	err = s.inProject(ctx, userID, projectID, RoleMember, func(c conn, p Project) error {
		cur, err := issueByID(ctx, c, projectID, id)
		if err != nil {
			return err
		}
		f := IssueFields{StateID: Opt[string]{Set: true, Value: &stateID}}
		if err := f.check(ctx, c, p, id); err != nil {
			return err
		}
		order, tight, err := place(ctx, c, stateID, id, beforeID)
		if err != nil {
			return err
		}
		ids := []string{id}
		if tight { // celah habis: nomori ulang satu kolom
			rows, err := c.rows(ctx, "SELECT id FROM issues WHERE state_id = ? AND id <> ? ORDER BY sort_order, id", stateID, id)
			others, err := collect(rows, err, func(r *sql.Rows, v *string) error { return r.Scan(v) })
			if err != nil {
				return err
			}
			for i, other := range others {
				if _, err := c.exec(ctx, "UPDATE issues SET sort_order = ?, version = version + 1 WHERE id = ?", float64(i+1)*sortGap, other); err != nil {
					return err
				}
			}
			ids = append(ids, others...)
			if order, _, err = place(ctx, c, stateID, id, beforeID); err != nil {
				return err
			}
		}
		if _, err := c.exec(ctx, "UPDATE issues SET state_id = ?, sort_order = ?, version = version + 1, updated_at = ? WHERE id = ?", stateID, order, now(), id); err != nil {
			return err
		}
		if err := stampDone(ctx, c, "id = ?", id); err != nil {
			return err
		}
		for _, one := range ids {
			d, err := issueByID(ctx, c, projectID, one)
			if err != nil {
				return err
			}
			if one == id {
				if err := recordChanges(ctx, c, userID, cur, d); err != nil {
					return err
				}
			}
			changed = append(changed, d.Issue)
		}
		return nil
	})
	return changed, err
}

func place(ctx context.Context, c conn, stateID, id, beforeID string) (order float64, tight bool, err error) {
	if beforeID == "" || beforeID == id {
		order, err = columnEnd(ctx, c, stateID)
		return order, false, err
	}
	var next float64
	err = c.row(ctx, "SELECT sort_order FROM issues WHERE id = ? AND state_id = ?", beforeID, stateID).Scan(&next)
	if errors.Is(err, sql.ErrNoRows) { // tetangganya baru saja dipindahkan orang lain
		order, err = columnEnd(ctx, c, stateID)
		return order, false, err
	}
	if err != nil {
		return 0, false, err
	}
	var prev sql.NullFloat64
	if err := c.row(ctx, "SELECT MAX(sort_order) FROM issues WHERE state_id = ? AND id <> ? AND sort_order < ?", stateID, id, next).Scan(&prev); err != nil {
		return 0, false, err
	}
	if !prev.Valid {
		return next - sortGap, false, nil
	}
	return prev.Float64 + (next-prev.Float64)/2, next-prev.Float64 < 0.001, nil
}

func (s *Store) DeleteIssue(ctx context.Context, userID, projectID, id string) error {
	return s.inProject(ctx, userID, projectID, RoleMember, func(c conn, p Project) error {
		cur, err := issueByID(ctx, c, projectID, id)
		if err != nil {
			return err
		}
		if p.Role != RoleAdmin && (cur.CreatedBy == nil || *cur.CreatedBy != userID) {
			return ErrForbidden
		}
		if err := dropFiles(ctx, c, "i.id = ?", id); err != nil {
			return err
		}
		_, err = c.exec(ctx, "DELETE FROM issues WHERE id = ?", id)
		return err
	})
}
