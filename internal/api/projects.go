package api

import (
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"sprintline/internal/store"
)

var (
	codePattern  = regexp.MustCompile(`^[A-Z][A-Z0-9]{0,9}$`)
	colorPattern = regexp.MustCompile(`^#[0-9a-f]{6}$`)
	groups       = map[string]bool{"backlog": true, "unstarted": true, "started": true, "completed": true, "cancelled": true}
	priorities   = map[string]bool{"urgent": true, "high": true, "medium": true, "low": true, "none": true}
)

func noContent(w http.ResponseWriter, err error) error {
	if err == nil {
		w.WriteHeader(http.StatusNoContent)
	}
	return err
}

// projectChanged memberi tahu browser lain bahwa pengaturan proyek perlu dimuat ulang.
func (s *Server) projectChanged(w http.ResponseWriter, r *http.Request, err error) error {
	if err == nil {
		s.hub.publish(r.PathValue("p"), "project", struct{}{})
	}
	return noContent(w, err)
}

// issuesChanged dipakai jika banyak tugas ikut berubah. Pengaturan proyek ikut dimuat ulang.
func (s *Server) issuesChanged(w http.ResponseWriter, r *http.Request, err error) error {
	if err == nil {
		s.hub.publish(r.PathValue("p"), "reload", struct{}{})
	}
	return noContent(w, err)
}

func (s *Server) listProjects(w http.ResponseWriter, r *http.Request, u store.User) error {
	list, err := s.store.Projects(r.Context(), u.ID, r.PathValue("ws"))
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, list)
}

func (s *Server) createProject(w http.ResponseWriter, r *http.Request, u store.User) error {
	var in struct {
		ID          string `json:"id"`
		Name        string `json:"name"`
		NetworkType string `json:"network_type"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	name, err := cleanName(in.Name)
	if err != nil {
		return err
	}
	if !store.ValidID(in.ID) || (in.NetworkType != "public" && in.NetworkType != "private") {
		return bad("Permintaan tidak valid.")
	}
	if !s.limit.allow("project|"+u.ID, 60, time.Hour) {
		return errLimited
	}
	p, err := s.store.CreateProject(r.Context(), u.ID, store.Project{ID: in.ID, WorkspaceID: r.PathValue("ws"), Name: name, NetworkType: in.NetworkType}, english(r))
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusCreated, p)
}

func (s *Server) getProject(w http.ResponseWriter, r *http.Request, u store.User) error {
	d, err := s.store.ProjectDetail(r.Context(), u.ID, r.PathValue("p"))
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, d)
}

func (s *Server) updateProject(w http.ResponseWriter, r *http.Request, u store.User) error {
	var in struct {
		Name        string `json:"name"`
		Identifier  string `json:"identifier"`
		Description string `json:"description"`
		NetworkType string `json:"network_type"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	name, err := cleanName(in.Name)
	if err != nil {
		return err
	}
	if !codePattern.MatchString(in.Identifier) {
		return bad("Kode harus 1-10 huruf besar atau angka, dan diawali huruf.")
	}
	if in.NetworkType != "public" && in.NetworkType != "private" {
		return bad("Visibilitas tidak dikenal.")
	}
	if utf8.RuneCountInString(in.Description) > 500 {
		return bad("Deskripsi proyek maksimal 500 karakter.")
	}
	err = s.store.UpdateProject(r.Context(), u.ID, store.Project{ID: r.PathValue("p"), Name: name, Identifier: in.Identifier, Description: in.Description, NetworkType: in.NetworkType})
	if err == nil {
		s.hub.recheck()
	}
	return s.projectChanged(w, r, err)
}

func (s *Server) deleteProject(w http.ResponseWriter, r *http.Request, u store.User) error {
	err := s.store.DeleteProject(r.Context(), u.ID, r.PathValue("p"))
	if err == nil {
		s.hub.recheck()
	}
	return s.projectChanged(w, r, err)
}

func (s *Server) setProjectMember(w http.ResponseWriter, r *http.Request, u store.User) error {
	var in struct{ Role string }
	if err := decode(r, &in); err != nil {
		return err
	}
	if !validRole(in.Role) {
		return bad("Role tidak dikenal.")
	}
	return s.changeProjectMember(w, r, u, in.Role)
}

func (s *Server) removeProjectMember(w http.ResponseWriter, r *http.Request, u store.User) error {
	return s.changeProjectMember(w, r, u, "")
}

func (s *Server) changeProjectMember(w http.ResponseWriter, r *http.Request, u store.User, role string) error {
	err := s.store.SetProjectMember(r.Context(), u.ID, r.PathValue("p"), r.PathValue("user"), role)
	if err == nil {
		s.hub.recheck()
	}
	return s.projectChanged(w, r, err)
}

func (s *Server) saveState(w http.ResponseWriter, r *http.Request, u store.User) error {
	var in struct{ Name, Color, Group string }
	if err := decode(r, &in); err != nil {
		return err
	}
	name, err := cleanName(in.Name)
	if err != nil {
		return err
	}
	if !colorPattern.MatchString(in.Color) || !groups[in.Group] {
		return bad("Warna atau kelompok status tidak valid.")
	}
	v := store.State{ID: r.PathValue("id"), Name: name, Color: in.Color, Group: in.Group}
	if v.ID == "" {
		err = s.store.CreateState(r.Context(), u.ID, r.PathValue("p"), v)
	} else {
		return s.issuesChanged(w, r, s.store.UpdateState(r.Context(), u.ID, r.PathValue("p"), v))
	}
	return s.projectChanged(w, r, err)
}

func (s *Server) orderStates(w http.ResponseWriter, r *http.Request, u store.User) error {
	var in struct{ IDs []string }
	if err := decode(r, &in); err != nil {
		return err
	}
	return s.projectChanged(w, r, s.store.OrderStates(r.Context(), u.ID, r.PathValue("p"), in.IDs))
}

func (s *Server) deleteState(w http.ResponseWriter, r *http.Request, u store.User) error {
	return s.projectChanged(w, r, s.store.DeleteState(r.Context(), u.ID, r.PathValue("p"), r.PathValue("id")))
}

func (s *Server) saveLabel(w http.ResponseWriter, r *http.Request, u store.User) error {
	var in struct{ Name, Color string }
	if err := decode(r, &in); err != nil {
		return err
	}
	name, err := cleanName(in.Name)
	if err != nil {
		return err
	}
	if !colorPattern.MatchString(in.Color) {
		return bad("Warna tidak valid.")
	}
	return s.projectChanged(w, r, s.store.SaveLabel(r.Context(), u.ID, r.PathValue("p"), store.Label{ID: r.PathValue("id"), Name: name, Color: in.Color}))
}

func (s *Server) deleteLabel(w http.ResponseWriter, r *http.Request, u store.User) error {
	return s.projectChanged(w, r, s.store.DeleteLabel(r.Context(), u.ID, r.PathValue("p"), r.PathValue("id")))
}

const pageSize = 500

func (s *Server) listIssues(w http.ResponseWriter, r *http.Request, u store.User) error {
	after := 0
	if v := r.URL.Query().Get("after"); v != "" {
		var err error
		if after, err = number(v); err != nil {
			return err
		}
	}
	list, err := s.store.Issues(r.Context(), u.ID, r.PathValue("p"), after, pageSize)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, map[string]any{"issues": list, "more": len(list) == pageSize})
}

func number(s string) (int, error) {
	n, err := strconv.ParseInt(s, 10, 32)
	if err != nil || n < 0 {
		return 0, store.ErrNotFound
	}
	return int(n), nil
}

func (s *Server) getIssue(w http.ResponseWriter, r *http.Request, u store.User) error {
	n, err := number(r.PathValue("number"))
	if err != nil {
		return err
	}
	d, err := s.store.IssueByNumber(r.Context(), u.ID, r.PathValue("p"), n)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, d)
}

func date(v string) (time.Time, error) {
	t, err := time.Parse(time.DateOnly, v)
	if err != nil || t.Year() < 1970 {
		return t, bad("Tanggal tidak valid.")
	}
	return t, nil
}

func checkFields(f *store.IssueFields) error {
	required := func(set bool, missing bool) bool { return set && missing }
	if required(f.Title.Set, f.Title.Value == nil) || required(f.StateID.Set, f.StateID.Value == nil) ||
		required(f.Priority.Set, f.Priority.Value == nil) || required(f.Description.Set, f.Description.Value == nil) {
		return bad("Kolom wajib tidak boleh kosong.")
	}
	if v := f.Title.Value; v != nil {
		*v = strings.Join(strings.Fields(*v), " ")
		if n := utf8.RuneCountInString(*v); n < 1 || n > 250 {
			return bad("Judul harus 1-250 karakter.")
		}
	}
	if v := f.Description.Value; v != nil {
		if tooLong(*v) {
			return bad("Deskripsi terlalu panjang.")
		}
		*v = cleanHTML(*v)
	}
	if v := f.Priority.Value; v != nil && !priorities[*v] {
		return bad("Prioritas tidak dikenal.")
	}
	if v := f.Estimate.Value; v != nil && (*v < 0 || *v > 999) {
		return bad("Estimasi harus 0-999.")
	}
	for _, v := range []*string{f.StartDate.Value, f.DueDate.Value} {
		if v != nil {
			if _, err := date(*v); err != nil {
				return err
			}
		}
	}
	if a, b := f.StartDate.Value, f.DueDate.Value; a != nil && b != nil && *a > *b {
		return bad("Tanggal mulai tidak boleh melewati tenggat.")
	}
	for _, v := range []*[]string{f.Assignees.Value, f.Labels.Value} {
		if v != nil && len(*v) > 20 {
			return bad("Maksimal 20 pilihan.")
		}
	}
	return nil
}

func (s *Server) createIssue(w http.ResponseWriter, r *http.Request, u store.User) error {
	var in struct {
		ID string `json:"id"`
		store.IssueFields
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	if !store.ValidID(in.ID) {
		return bad("ID tidak valid.")
	}
	if in.Title.Value == nil {
		return bad("Judul wajib diisi.")
	}
	if err := checkFields(&in.IssueFields); err != nil {
		return err
	}
	if !s.limit.allow("issue|"+u.ID, 300, 10*time.Minute) {
		return errLimited
	}
	d, err := s.store.CreateIssue(r.Context(), u.ID, r.PathValue("p"), in.ID, in.IssueFields)
	if err != nil {
		return err
	}
	s.hub.publish(r.PathValue("p"), "issue", d.Issue)
	s.hub.notify(d.Notified)
	return writeJSON(w, http.StatusCreated, d)
}

func (s *Server) updateIssue(w http.ResponseWriter, r *http.Request, u store.User) error {
	var in struct {
		Version int `json:"version"`
		store.IssueFields
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	if err := checkFields(&in.IssueFields); err != nil {
		return err
	}
	d, err := s.store.UpdateIssue(r.Context(), u.ID, r.PathValue("p"), r.PathValue("id"), in.Version, in.IssueFields)
	if err != nil {
		return err
	}
	s.hub.publish(r.PathValue("p"), "issue", d.Issue)
	s.hub.notify(d.Notified)
	return writeJSON(w, http.StatusOK, d)
}

func (s *Server) moveIssue(w http.ResponseWriter, r *http.Request, u store.User) error {
	var in struct {
		StateID  string `json:"state_id"`
		BeforeID string `json:"before_id"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	changed, err := s.store.MoveIssue(r.Context(), u.ID, r.PathValue("p"), r.PathValue("id"), in.StateID, in.BeforeID)
	if err != nil {
		return err
	}
	if len(changed) > 30 { // satu kolom dinomori ulang: lebih murah memuat ulang daftar
		s.hub.publish(r.PathValue("p"), "reload", struct{}{})
	} else {
		for _, v := range changed {
			s.hub.publish(r.PathValue("p"), "issue", v)
		}
	}
	return writeJSON(w, http.StatusOK, changed)
}

func (s *Server) deleteIssue(w http.ResponseWriter, r *http.Request, u store.User) error {
	id := r.PathValue("id")
	err := s.store.DeleteIssue(r.Context(), u.ID, r.PathValue("p"), id)
	if err == nil {
		s.wake() // lampirannya dihapus di latar belakang
		s.hub.publish(r.PathValue("p"), "deleted", map[string]string{"id": id})
	}
	return noContent(w, err)
}
