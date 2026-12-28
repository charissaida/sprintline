package api

import (
	"net/http"

	"sprintline/internal/store"
)

func (s *Server) saveCycle(w http.ResponseWriter, r *http.Request, u store.User) error {
	var in struct {
		Name      string `json:"name"`
		StartDate string `json:"start_date"`
		EndDate   string `json:"end_date"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	name, err := cleanName(in.Name)
	if err != nil {
		return err
	}
	start, err := date(in.StartDate)
	if err != nil {
		return err
	}
	end, err := date(in.EndDate)
	if err != nil {
		return err
	}
	if end.Before(start) {
		return bad("Tanggal selesai tidak boleh sebelum tanggal mulai.")
	}
	if end.After(start.AddDate(1, 0, 0)) { // browser menggambar satu titik per hari
		return bad("Sprint maksimal berlangsung 1 tahun.")
	}
	return s.projectChanged(w, r, s.store.SaveCycle(r.Context(), u.ID, r.PathValue("p"), store.Cycle{ID: r.PathValue("id"), Name: name, StartDate: in.StartDate, EndDate: in.EndDate}))
}

func (s *Server) saveModule(w http.ResponseWriter, r *http.Request, u store.User) error {
	var in struct {
		Name       string   `json:"name"`
		LeadID     *string  `json:"lead_id"`
		TargetDate *string  `json:"target_date"`
		Members    []string `json:"members"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	name, err := cleanName(in.Name)
	if err != nil {
		return err
	}
	if in.TargetDate != nil {
		if _, err := date(*in.TargetDate); err != nil {
			return err
		}
	}
	if len(in.Members) > 20 {
		return bad("Maksimal 20 pilihan.")
	}
	return s.projectChanged(w, r, s.store.SaveModule(r.Context(), u.ID, r.PathValue("p"), store.Module{ID: r.PathValue("id"), Name: name, LeadID: in.LeadID, TargetDate: in.TargetDate, Members: in.Members}))
}

func (s *Server) deleteCycle(w http.ResponseWriter, r *http.Request, u store.User) error {
	return s.issuesChanged(w, r, s.store.DeleteCycle(r.Context(), u.ID, r.PathValue("p"), r.PathValue("id")))
}

func (s *Server) deleteModule(w http.ResponseWriter, r *http.Request, u store.User) error {
	return s.issuesChanged(w, r, s.store.DeleteModule(r.Context(), u.ID, r.PathValue("p"), r.PathValue("id")))
}
