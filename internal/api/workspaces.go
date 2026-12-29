package api

import (
	"net/http"
	"regexp"
	"time"

	"sprintline/internal/auth"
	"sprintline/internal/store"
)

var slugPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,38}[a-z0-9]$`)

func (s *Server) updateWorkspace(w http.ResponseWriter, r *http.Request, u store.User) error {
	var in struct{ Name, Slug string }
	if err := decode(r, &in); err != nil {
		return err
	}
	name, err := cleanName(in.Name)
	if err != nil {
		return err
	}
	if !slugPattern.MatchString(in.Slug) {
		return bad("Alamat harus 3-40 karakter: huruf kecil, angka, atau tanda hubung.")
	}
	if err := s.store.UpdateWorkspace(r.Context(), u.ID, r.PathValue("ws"), name, in.Slug); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func validRole(r string) bool {
	return r == store.RoleAdmin || r == store.RoleMember || r == store.RoleGuest
}

func (s *Server) createWorkspace(w http.ResponseWriter, r *http.Request, u store.User) error {
	var in struct{ ID, Name string }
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
	if !s.limit.allow("workspace|"+u.ID, 20, time.Hour) {
		return errLimited
	}
	ws, err := s.store.CreateWorkspace(r.Context(), u.ID, in.ID, name)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusCreated, ws)
}

func (s *Server) getWorkspace(w http.ResponseWriter, r *http.Request, u store.User) error {
	ws, err := s.store.Workspace(r.Context(), u.ID, r.PathValue("ws"))
	if err != nil {
		return err
	}
	members, err := s.store.Members(r.Context(), ws.ID)
	if err != nil {
		return err
	}
	if ws.Role == store.RoleGuest { // tamu umumnya orang luar, jadi hanya melihat emailnya sendiri
		for i := range members {
			if members[i].UserID != u.ID {
				members[i].Email = ""
			}
		}
	}
	out := map[string]any{"workspace": ws, "members": members}
	if ws.Role == store.RoleAdmin {
		if out["invitations"], err = s.store.Invitations(r.Context(), ws.ID); err != nil {
			return err
		}
	}
	return writeJSON(w, http.StatusOK, out)
}

func (s *Server) updateMember(w http.ResponseWriter, r *http.Request, u store.User) error {
	var in struct{ Role string }
	if err := decode(r, &in); err != nil {
		return err
	}
	if !validRole(in.Role) {
		return bad("Role tidak dikenal.")
	}
	return s.setMember(w, r, u, in.Role)
}

func (s *Server) removeMember(w http.ResponseWriter, r *http.Request, u store.User) error {
	return s.setMember(w, r, u, "")
}

func (s *Server) setMember(w http.ResponseWriter, r *http.Request, u store.User, role string) error {
	if err := s.store.SetMember(r.Context(), u.ID, r.PathValue("ws"), r.PathValue("user"), role); err != nil {
		return err
	}
	s.hub.recheck()
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Server) createInvitation(w http.ResponseWriter, r *http.Request, u store.User) error {
	var in struct {
		Email   string `json:"email"`
		Role    string `json:"role"`
		MaxUses int    `json:"max_uses"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	if !validRole(in.Role) {
		return bad("Role tidak dikenal.")
	}
	inv := store.Invitation{WorkspaceID: r.PathValue("ws"), Role: in.Role, MaxUses: in.MaxUses}
	if in.Email != "" {
		email, ok := auth.NormalizeEmail(in.Email)
		if !ok {
			return bad("Alamat email tidak valid.")
		}
		inv.Email, inv.MaxUses = email, 1
	} else {
		if in.MaxUses < 1 || in.MaxUses > 500 {
			return bad("Jumlah pemakaian tautan harus 1-500.")
		}
		if in.Role == store.RoleAdmin {
			return bad("Admin hanya dapat diundang lewat email.")
		}
	}
	if !s.limit.allow("invite|"+u.ID, 60, time.Hour) || inv.Email != "" && !s.limit.allow("invite-to|"+inv.Email, 5, time.Hour) {
		return errLimited
	}
	inv, token, err := s.store.CreateInvitation(r.Context(), u.ID, inv, english(r))
	if err != nil {
		return err
	}
	out := map[string]any{"invitation": inv}
	if token != "" {
		out["url"] = s.cfg.BaseURL + "/invite#" + token
	} else {
		s.wake()
	}
	return writeJSON(w, http.StatusCreated, out)
}

func (s *Server) revokeInvitation(w http.ResponseWriter, r *http.Request, u store.User) error {
	if err := s.store.RevokeInvitation(r.Context(), u.ID, r.PathValue("ws"), r.PathValue("id")); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Server) previewInvitation(w http.ResponseWriter, r *http.Request) error {
	var in struct{ Token string }
	if err := decode(r, &in); err != nil {
		return err
	}
	if err := s.byIP(r, "token", 60, time.Minute); err != nil {
		return err
	}
	inv, err := s.store.InvitationByToken(r.Context(), in.Token)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, map[string]string{"workspace": inv.Workspace, "role": inv.Role, "email": inv.Email})
}

func (s *Server) acceptInvitation(w http.ResponseWriter, r *http.Request, u store.User) error {
	var in struct{ Token string }
	if err := decode(r, &in); err != nil {
		return err
	}
	if err := s.byIP(r, "token", 60, time.Minute); err != nil {
		return err
	}
	id, err := s.store.AcceptInvitation(r.Context(), u, in.Token)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, map[string]string{"workspace_id": id})
}
