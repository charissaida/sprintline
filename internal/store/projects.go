package store

import (
	"context"
	"database/sql"
	"strconv"
	"strings"
	"unicode"
)

// InvalidError adalah penolakan yang pesannya aman ditampilkan ke pengguna.
type InvalidError string

func (e InvalidError) Error() string { return string(e) }

// StateUsedError berisi jumlah tugas yang masih memakai status yang akan dihapus.
type StateUsedError int

func (e StateUsedError) Error() string {
	return "status masih dipakai " + strconv.Itoa(int(e)) + " tugas"
}

type Project struct {
	ID          string `json:"id"`
	WorkspaceID string `json:"workspace_id"`
	Name        string `json:"name"`
	Identifier  string `json:"identifier"`
	Description string `json:"description"`
	NetworkType string `json:"network_type"`
	Role        string `json:"role"`
}

type State struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Color    string `json:"color"`
	Group    string `json:"group"`
	Sequence int    `json:"sequence"`
}

type Label struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Color string `json:"color"`
}

type Person struct {
	UserID string `json:"user_id"`
	Name   string `json:"name"`
	Role   string `json:"role"`
	// Explicit berarti ditambahkan langsung ke proyek, bukan mendapat akses dari workspace.
	Explicit bool `json:"explicit"`
}

type ProjectDetail struct {
	Project Project  `json:"project"`
	States  []State  `json:"states"`
	Labels  []Label  `json:"labels"`
	People  []Person `json:"people"`
	Cycles  []Cycle  `json:"cycles"`
	Modules []Module `json:"modules"`
	Views   []View   `json:"views"`
}

func rank(role string) int {
	return map[string]int{RoleGuest: 1, RoleMember: 2, RoleAdmin: 3}[role]
}

// projectRole menggabungkan role workspace dan proyek. Hasil kosong berarti tanpa akses.
func projectRole(workspaceRole, memberRole, network string) string {
	switch {
	case workspaceRole == "" || workspaceRole == RoleAdmin:
		return workspaceRole
	case workspaceRole == RoleGuest && memberRole == RoleAdmin:
		return RoleMember
	case memberRole != "":
		return memberRole
	case network == "public" && workspaceRole == RoleMember:
		return RoleMember
	}
	return ""
}

const projectSelect = `SELECT p.id, p.workspace_id, p.name, p.identifier, p.description, p.network_type, w.role, COALESCE(m.role, '')
	FROM projects p JOIN workspace_members w ON w.workspace_id = p.workspace_id AND w.user_id = ?
	LEFT JOIN project_members m ON m.project_id = p.id AND m.user_id = w.user_id`

func scanProject(scan func(...any) error, p *Project) error {
	var ws, pm string
	if err := scan(&p.ID, &p.WorkspaceID, &p.Name, &p.Identifier, &p.Description, &p.NetworkType, &ws, &pm); err != nil {
		return err
	}
	p.Role = projectRole(ws, pm, p.NetworkType)
	return nil
}

func projectFor(ctx context.Context, c conn, userID, id string) (p Project, err error) {
	if err = scanProject(c.row(ctx, projectSelect+" WHERE p.id = ?", userID, id).Scan, &p); err != nil {
		return p, notFound(err)
	}
	if p.Role == "" {
		return Project{}, ErrNotFound
	}
	return p, nil
}

func (s *Store) Project(ctx context.Context, userID, id string) (Project, error) {
	return projectFor(ctx, s.conn, userID, id)
}

func (s *Store) Projects(ctx context.Context, userID, workspaceID string) ([]Project, error) {
	if _, err := roleOf(ctx, s.conn, workspaceID, userID); err != nil {
		return nil, err
	}
	rows, err := s.rows(ctx, projectSelect+" WHERE p.workspace_id = ? ORDER BY p.name, p.id", userID, workspaceID)
	all, err := collect(rows, err, func(r *sql.Rows, p *Project) error { return scanProject(r.Scan, p) })
	out := []Project{}
	for _, p := range all {
		if p.Role != "" {
			out = append(out, p)
		}
	}
	return out, err
}

func (s *Store) ProjectDetail(ctx context.Context, userID, id string) (d ProjectDetail, err error) {
	if d.Project, err = s.Project(ctx, userID, id); err != nil {
		return d, err
	}
	rows, err := s.rows(ctx, "SELECT id, name, color, group_type, sequence FROM states WHERE project_id = ? ORDER BY sequence, id", id)
	if d.States, err = collect(rows, err, func(r *sql.Rows, v *State) error {
		return r.Scan(&v.ID, &v.Name, &v.Color, &v.Group, &v.Sequence)
	}); err != nil {
		return d, err
	}
	rows, err = s.rows(ctx, "SELECT id, name, color FROM labels WHERE project_id = ? ORDER BY name, id", id)
	if d.Labels, err = collect(rows, err, func(r *sql.Rows, v *Label) error { return r.Scan(&v.ID, &v.Name, &v.Color) }); err != nil {
		return d, err
	}
	if d.People, err = people(ctx, s.conn, d.Project); err != nil {
		return d, err
	}
	if d.Cycles, err = cycles(ctx, s.conn, id); err != nil {
		return d, err
	}
	if d.Modules, err = modules(ctx, s.conn, id); err != nil {
		return d, err
	}
	d.Views, err = views(ctx, s.conn, userID, id)
	return d, err
}

// people memuat semua orang yang dapat membuka proyek.
func people(ctx context.Context, c conn, p Project) ([]Person, error) {
	rows, err := c.rows(ctx, `SELECT u.id, u.name, w.role, COALESCE(m.role, '') FROM workspace_members w
		JOIN users u ON u.id = w.user_id LEFT JOIN project_members m ON m.project_id = ? AND m.user_id = w.user_id
		WHERE w.workspace_id = ? ORDER BY u.name, u.id`, p.ID, p.WorkspaceID)
	all, err := collect(rows, err, func(r *sql.Rows, v *Person) error {
		var ws, pm string
		if err := r.Scan(&v.UserID, &v.Name, &ws, &pm); err != nil {
			return err
		}
		v.Role, v.Explicit = projectRole(ws, pm, p.NetworkType), pm != ""
		return nil
	})
	out := []Person{}
	for _, v := range all {
		if v.Role != "" {
			out = append(out, v)
		}
	}
	return out, err
}

// haveAccess menolak dengan message jika salah satu orang tidak dapat membuka proyek.
func haveAccess(ctx context.Context, c conn, p Project, ids []string, message InvalidError) error {
	if len(ids) == 0 {
		return nil
	}
	all, err := people(ctx, c, p)
	if err != nil {
		return err
	}
	allowed := map[string]bool{}
	for _, person := range all {
		allowed[person.UserID] = true
	}
	for _, id := range ids {
		if !allowed[id] {
			return message
		}
	}
	return nil
}

// inProject menjalankan perubahan dengan baris proyek terkunci. Semua perubahan pada
// satu proyek berjalan bergiliran, dan hak akses diperiksa setelah kunci didapat.
func (s *Store) inProject(ctx context.Context, userID, id, need string, fn func(conn, Project) error) error {
	return s.tx(ctx, func(c conn) error {
		if err := c.lock(ctx, "projects", id); err != nil {
			return err
		}
		p, err := projectFor(ctx, c, userID, id)
		if err != nil {
			return err
		}
		if rank(p.Role) < rank(need) {
			return ErrForbidden
		}
		return fn(c, p)
	})
}

// English dipakai jika pembuat proyek memakai bahasa Inggris.
var defaultStates = []struct{ Name, English, Color, Group string }{
	{"Backlog", "Backlog", "#8a8a86", "backlog"},
	{"Rencana", "To do", "#6b6b68", "unstarted"},
	{"Dikerjakan", "In progress", "#c2452a", "started"},
	{"Ditinjau", "In review", "#b9705c", "started"},
	{"Selesai", "Done", "#6b6b68", "completed"},
	{"Dibatalkan", "Cancelled", "#8a8a86", "cancelled"},
}

// CreateProject aman diulang dengan ID yang sama, seperti CreateWorkspace.
func (s *Store) CreateProject(ctx context.Context, userID string, in Project, english bool) (p Project, err error) {
	err = s.tx(ctx, func(c conn) error {
		if err := c.lock(ctx, "workspaces", in.WorkspaceID); err != nil {
			return err
		}
		role, err := roleOf(ctx, c, in.WorkspaceID, userID)
		if err != nil {
			return err
		}
		if role == RoleGuest {
			return ErrForbidden
		}
		rows, err := c.rows(ctx, "SELECT id, identifier FROM projects WHERE workspace_id = ?", in.WorkspaceID)
		taken := map[string]bool{}
		existing, err := collect(rows, err, func(r *sql.Rows, v *Project) error { return r.Scan(&v.ID, &v.Identifier) })
		if err != nil {
			return err
		}
		for _, v := range existing {
			if v.ID == in.ID {
				if p, err = projectFor(ctx, c, userID, in.ID); err != nil || p.Name != in.Name {
					return ErrConflict
				}
				return nil
			}
			taken[v.Identifier] = true
		}
		if len(existing) >= 500 {
			return InvalidError("Ruang kerja sudah mencapai batas 500 proyek.")
		}
		base := identifier(in.Name)
		in.Identifier = base
		for i := 2; taken[in.Identifier]; i++ {
			in.Identifier = base + strconv.Itoa(i)
		}
		if _, err := c.exec(ctx, "INSERT INTO projects (id, workspace_id, name, identifier, description, network_type, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)",
			in.ID, in.WorkspaceID, in.Name, in.Identifier, in.Description, in.NetworkType, now()); err != nil {
			return err
		}
		memberRole := RoleAdmin
		if _, err := c.exec(ctx, "INSERT INTO project_members (project_id, user_id, role) VALUES (?, ?, ?)", in.ID, userID, memberRole); err != nil {
			return err
		}
		for i, v := range defaultStates {
			name := v.Name
			if english {
				name = v.English
			}
			if _, err := c.exec(ctx, "INSERT INTO states (id, project_id, name, color, group_type, sequence) VALUES (?, ?, ?, ?, ?, ?)", NewID(), in.ID, name, v.Color, v.Group, i); err != nil {
				return err
			}
		}
		p = in
		p.Role = RoleAdmin
		return nil
	})
	if isUnique(err) { // ID dipakai proyek di workspace lain
		err = ErrConflict
	}
	return p, err
}

// identifier membuat kode dari inisial, atau tiga huruf pertama jika namanya satu kata.
func identifier(name string) string {
	words := strings.FieldsFunc(strings.ToUpper(strings.ReplaceAll(slugify(name), "-", " ")), unicode.IsSpace)
	code := ""
	if len(words) == 1 {
		code = words[0][:min(3, len(words[0]))]
	} else {
		for _, w := range words[:min(4, len(words))] {
			code += w[:1]
		}
	}
	if code[0] < 'A' {
		code = "P" + code
	}
	return code
}

func (s *Store) UpdateProject(ctx context.Context, userID string, in Project) error {
	err := s.inProject(ctx, userID, in.ID, RoleAdmin, func(c conn, _ Project) error {
		_, err := c.exec(ctx, "UPDATE projects SET name = ?, identifier = ?, description = ?, network_type = ? WHERE id = ?",
			in.Name, in.Identifier, in.Description, in.NetworkType, in.ID)
		return err
	})
	if isUnique(err) {
		return InvalidError("Kode itu sudah dipakai proyek lain.")
	}
	return err
}

func (s *Store) DeleteProject(ctx context.Context, userID, id string) error {
	return s.inProject(ctx, userID, id, RoleAdmin, func(c conn, _ Project) error {
		if err := dropFiles(ctx, c, "i.project_id = ?", id); err != nil {
			return err
		}
		if _, err := c.exec(ctx, "DELETE FROM issues WHERE project_id = ?", id); err != nil {
			return err
		}
		_, err := c.exec(ctx, "DELETE FROM projects WHERE id = ?", id)
		return err
	})
}

// SetProjectMember menambah, mengubah, atau (role kosong) menghapus akses langsung ke proyek.
func (s *Store) SetProjectMember(ctx context.Context, userID, id, targetID, role string) error {
	p, err := s.Project(ctx, userID, id)
	if err != nil {
		return err
	}
	return s.tx(ctx, func(c conn) error {
		// Workspace dikunci dulu, sama seperti SetMember, agar tidak ada akses tersisa
		// bila orangnya dikeluarkan dari workspace pada saat yang sama.
		if err := c.lock(ctx, "workspaces", p.WorkspaceID); err != nil {
			return err
		}
		if err := c.lock(ctx, "projects", id); err != nil {
			return err
		}
		p, err := projectFor(ctx, c, userID, id)
		if err != nil {
			return err
		}
		if p.Role != RoleAdmin {
			return ErrForbidden
		}
		wsRole, err := roleOf(ctx, c, p.WorkspaceID, targetID)
		if err != nil {
			return err
		}
		if wsRole == RoleGuest && role == RoleAdmin {
			return InvalidError("Tamu ruang kerja tidak dapat menjadi admin proyek.")
		}
		if role == "" {
			_, err = c.exec(ctx, "DELETE FROM project_members WHERE project_id = ? AND user_id = ?", id, targetID)
		} else {
			_, err = c.exec(ctx, `INSERT INTO project_members (project_id, user_id, role) VALUES (?, ?, ?)
				ON CONFLICT (project_id, user_id) DO UPDATE SET role = excluded.role`, id, targetID, role)
		}
		return err
	})
}

func (s *Store) CreateState(ctx context.Context, userID, projectID string, v State) error {
	return s.inProject(ctx, userID, projectID, RoleAdmin, func(c conn, _ Project) error {
		var n, last int
		if err := c.row(ctx, "SELECT COUNT(*), COALESCE(MAX(sequence), 0) FROM states WHERE project_id = ?", projectID).Scan(&n, &last); err != nil {
			return err
		}
		if n >= 30 {
			return InvalidError("Satu proyek maksimal memiliki 30 status.")
		}
		_, err := c.exec(ctx, "INSERT INTO states (id, project_id, name, color, group_type, sequence) VALUES (?, ?, ?, ?, ?, ?)", NewID(), projectID, v.Name, v.Color, v.Group, last+1)
		return err
	})
}

func (s *Store) UpdateState(ctx context.Context, userID, projectID string, v State) error {
	return s.inProject(ctx, userID, projectID, RoleAdmin, func(c conn, _ Project) error {
		var group string
		if err := c.row(ctx, "SELECT group_type FROM states WHERE id = ? AND project_id = ?", v.ID, projectID).Scan(&group); err != nil {
			return notFound(err)
		}
		if _, err := c.exec(ctx, "UPDATE states SET name = ?, color = ?, group_type = ? WHERE id = ?", v.Name, v.Color, v.Group, v.ID); err != nil || group == v.Group {
			return err
		}
		if _, err := c.exec(ctx, "UPDATE issues SET version = version + 1 WHERE state_id = ?", v.ID); err != nil {
			return err
		}
		return stampDone(ctx, c, "state_id = ?", v.ID)
	})
}

func (s *Store) DeleteState(ctx context.Context, userID, projectID, id string) error {
	return s.inProject(ctx, userID, projectID, RoleAdmin, func(c conn, _ Project) error {
		var used, states int
		if err := c.row(ctx, "SELECT COUNT(*) FROM issues WHERE state_id = ? AND project_id = ?", id, projectID).Scan(&used); err != nil {
			return err
		}
		if used > 0 {
			return StateUsedError(used)
		}
		if err := c.row(ctx, "SELECT COUNT(*) FROM states WHERE project_id = ?", projectID).Scan(&states); err != nil {
			return err
		}
		if states < 2 {
			return InvalidError("Proyek harus memiliki minimal satu status.")
		}
		return affected(c.exec(ctx, "DELETE FROM states WHERE id = ? AND project_id = ?", id, projectID))
	})
}

// OrderStates menolak daftar yang tidak lengkap, misalnya karena status baru saja ditambah orang lain.
func (s *Store) OrderStates(ctx context.Context, userID, projectID string, ids []string) error {
	return s.inProject(ctx, userID, projectID, RoleAdmin, func(c conn, _ Project) error {
		var total int
		if err := c.row(ctx, "SELECT COUNT(*) FROM states WHERE project_id = ?", projectID).Scan(&total); err != nil {
			return err
		}
		if ids = unique(ids); len(ids) != total {
			return ErrConflict
		}
		for i, id := range ids {
			if err := affected(c.exec(ctx, "UPDATE states SET sequence = ? WHERE id = ? AND project_id = ?", i, id, projectID)); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) SaveLabel(ctx context.Context, userID, projectID string, v Label) error {
	err := s.inProject(ctx, userID, projectID, RoleMember, func(c conn, _ Project) error {
		if v.ID != "" {
			return affected(c.exec(ctx, "UPDATE labels SET name = ?, color = ? WHERE id = ? AND project_id = ?", v.Name, v.Color, v.ID, projectID))
		}
		var n int
		if err := c.row(ctx, "SELECT COUNT(*) FROM labels WHERE project_id = ?", projectID).Scan(&n); err != nil {
			return err
		}
		if n >= 200 {
			return InvalidError("Satu proyek maksimal memiliki 200 label.")
		}
		_, err := c.exec(ctx, "INSERT INTO labels (id, project_id, name, color) VALUES (?, ?, ?, ?)", NewID(), projectID, v.Name, v.Color)
		return err
	})
	if isUnique(err) {
		return InvalidError("Label dengan nama itu sudah ada.")
	}
	return err
}

func (s *Store) DeleteLabel(ctx context.Context, userID, projectID, id string) error {
	return s.inProject(ctx, userID, projectID, RoleMember, func(c conn, _ Project) error {
		return affected(c.exec(ctx, "DELETE FROM labels WHERE id = ? AND project_id = ?", id, projectID))
	})
}

func affected(n int64, err error) error {
	if err == nil && n == 0 {
		return ErrNotFound
	}
	return err
}

func unique(ids []string) []string {
	seen, out := map[string]bool{}, []string{}
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}
