package api

import (
	"net/http"
	"time"

	"sprintline/internal/push"
	"sprintline/internal/store"
)

func (s *Server) updateMe(w http.ResponseWriter, r *http.Request, u store.User) error {
	var in struct {
		EmailOff bool `json:"email_off"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	return noContent(w, s.store.SetEmailOff(r.Context(), u.ID, in.EmailOff))
}

func (s *Server) notifications(w http.ResponseWriter, r *http.Request, u store.User) error {
	list, err := s.store.Notifications(r.Context(), u.ID)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, list)
}

func (s *Server) unread(w http.ResponseWriter, r *http.Request, u store.User) error {
	n, err := s.store.Unread(r.Context(), u.ID)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, map[string]int{"unread": n})
}

func (s *Server) readNotifications(w http.ResponseWriter, r *http.Request, u store.User) error {
	var in struct {
		IssueID string `json:"issue_id"`
		PageID  string `json:"page_id"`
		Until   int64  `json:"until"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	if in.Until == 0 {
		in.Until = time.Now().UnixMilli()
	}
	n, err := s.store.ReadNotifications(r.Context(), u.ID, in.IssueID+in.PageID, in.Until)
	if n > 0 {
		s.hub.notify([]string{u.ID}) // tab dan perangkat lain ikut diperbarui
	}
	return noContent(w, err)
}

func (s *Server) subscribe(w http.ResponseWriter, r *http.Request, u store.User) error {
	var in push.Subscription
	if err := decode(r, &in); err != nil {
		return err
	}
	if !in.Valid() {
		return bad("Browser ini tidak mendukung notifikasi push.")
	}
	if !s.limit.allow("push|"+u.ID, 60, 10*time.Minute) {
		return errLimited
	}
	c, err := r.Cookie(cookieName)
	if err != nil {
		return err
	}
	return noContent(w, s.store.Subscribe(r.Context(), u.ID, c.Value, in.Endpoint, in.P256dh, in.Auth))
}

func (s *Server) unsubscribe(w http.ResponseWriter, r *http.Request, u store.User) error {
	var in struct{ Endpoint string }
	if err := decode(r, &in); err != nil {
		return err
	}
	return noContent(w, s.store.Unsubscribe(r.Context(), u.ID, in.Endpoint))
}
