package api

import (
	"encoding/json"
	"net/http"
	"regexp"
	"time"
	"unicode/utf8"

	"sprintline/internal/store"
)

func (s *Server) listPages(w http.ResponseWriter, r *http.Request, u store.User) error {
	list, err := s.store.Pages(r.Context(), u.ID, r.PathValue("p"))
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, list)
}

func (s *Server) getPage(w http.ResponseWriter, r *http.Request, u store.User) error {
	v, err := s.store.Page(r.Context(), u.ID, r.PathValue("p"), r.PathValue("id"))
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, v)
}

// pagesChanged tidak menyebut halaman mana, agar halaman pribadi tidak terungkap.
func (s *Server) pagesChanged(r *http.Request) {
	s.hub.publish(r.PathValue("p"), "pages", struct{}{})
}

func validAccess(v string) bool { return v == store.AccessPublic || v == store.AccessPrivate }

func (s *Server) createPage(w http.ResponseWriter, r *http.Request, u store.User) error {
	var in struct{ ID, Name, Access string }
	if err := decode(r, &in); err != nil {
		return err
	}
	if !store.ValidID(in.ID) {
		return bad("ID tidak valid.")
	}
	name, err := cleanName(in.Name)
	if err != nil {
		return err
	}
	if !validAccess(in.Access) {
		return bad("Visibilitas tidak dikenal.")
	}
	v, err := s.store.CreatePage(r.Context(), u.ID, r.PathValue("p"), in.ID, name, in.Access)
	if err != nil {
		return err
	}
	s.pagesChanged(r)
	return writeJSON(w, http.StatusCreated, v)
}

func (s *Server) updatePage(w http.ResponseWriter, r *http.Request, u store.User) error {
	var in struct {
		Version int `json:"version"`
		store.PageFields
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	f := &in.PageFields
	if f.Name.Set && f.Name.Value == nil || f.Body.Set && f.Body.Value == nil || f.Locked.Set && f.Locked.Value == nil || f.Access.Set && f.Access.Value == nil {
		return bad("Kolom wajib tidak boleh kosong.")
	}
	if v := f.Name.Value; v != nil {
		var err error
		if *v, err = cleanName(*v); err != nil {
			return err
		}
	}
	if v := f.Body.Value; v != nil {
		if tooLong(*v) {
			return bad("Halaman terlalu panjang. Bagi menjadi beberapa halaman.")
		}
		*v = cleanHTML(*v)
	}
	if v := f.Access.Value; v != nil && !validAccess(*v) {
		return bad("Visibilitas tidak dikenal.")
	}
	if !s.limit.allow("page|"+u.ID, 300, 10*time.Minute) {
		return errLimited
	}
	v, err := s.store.UpdatePage(r.Context(), u.ID, r.PathValue("p"), r.PathValue("id"), in.Version, *f)
	if err != nil {
		return err
	}
	s.pagesChanged(r)
	s.hub.notify(v.Notified)
	return writeJSON(w, http.StatusOK, v)
}

func (s *Server) deletePage(w http.ResponseWriter, r *http.Request, u store.User) error {
	err := s.store.DeletePage(r.Context(), u.ID, r.PathValue("p"), r.PathValue("id"))
	if err == nil {
		s.pagesChanged(r)
	}
	return noContent(w, err)
}

// viewFilters adalah satu-satunya bentuk yang diterima. Pasangannya ada di web/src/lib/filter.ts.
type viewFilters struct {
	Query    string   `json:"query,omitempty"`
	State    []string `json:"state,omitempty"`
	Priority []string `json:"priority,omitempty"`
	Assignee []string `json:"assignee,omitempty"`
	Creator  []string `json:"creator,omitempty"`
	Label    []string `json:"label,omitempty"`
	Cycle    []string `json:"cycle,omitempty"`
	Module   []string `json:"module,omitempty"`
	Due      []string `json:"due,omitempty"`
	Group    string   `json:"group,omitempty"`
	Sort     string   `json:"sort,omitempty"`
	Down     bool     `json:"down,omitempty"`
}

var (
	layouts    = map[string]bool{"list": true, "board": true, "table": true, "calendar": true, "gantt": true}
	viewGroups = map[string]bool{"": true, "state": true, "priority": true, "assignee": true, "cycle": true, "module": true}
	sorts      = map[string]bool{"": true, "number": true, "title": true, "state": true, "priority": true, "start_date": true, "due_date": true, "estimate": true, "cycle": true, "module": true}
	filterItem = regexp.MustCompile(`^[0-9a-z-]{1,36}$`)
)

func (f viewFilters) valid() bool {
	if utf8.RuneCountInString(f.Query) > 100 || !viewGroups[f.Group] || !sorts[f.Sort] {
		return false
	}
	for _, list := range [][]string{f.State, f.Priority, f.Assignee, f.Creator, f.Label, f.Cycle, f.Module, f.Due} {
		if len(list) > 50 {
			return false
		}
		for _, v := range list {
			if !filterItem.MatchString(v) {
				return false
			}
		}
	}
	return true
}

func (s *Server) saveView(w http.ResponseWriter, r *http.Request, u store.User) error {
	var in struct {
		Name    string      `json:"name"`
		Layout  string      `json:"layout"`
		Access  string      `json:"access"`
		Filters viewFilters `json:"filters"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	name, err := cleanName(in.Name)
	if err != nil {
		return err
	}
	if !validAccess(in.Access) {
		return bad("Visibilitas tidak dikenal.")
	}
	if !layouts[in.Layout] || !in.Filters.valid() {
		return bad("Tampilan atau saringan tidak valid.")
	}
	filters, err := json.Marshal(in.Filters)
	if err != nil {
		return err
	}
	p := r.PathValue("p")
	id, err := s.store.SaveView(r.Context(), u.ID, p, store.View{ID: r.PathValue("id"), Name: name, Layout: in.Layout, Access: in.Access, Filters: filters})
	if err != nil {
		return err
	}
	s.hub.publish(p, "project", struct{}{})
	return writeJSON(w, http.StatusOK, map[string]string{"id": id})
}

func (s *Server) deleteView(w http.ResponseWriter, r *http.Request, u store.User) error {
	return s.projectChanged(w, r, s.store.DeleteView(r.Context(), u.ID, r.PathValue("p"), r.PathValue("id")))
}
