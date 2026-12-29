package api

import (
	"errors"
	"net/http"
	"time"

	"sprintline/internal/auth"
	"sprintline/internal/store"
)

func (s *Server) setCookie(w http.ResponseWriter, token string, maxAge int) {
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: token, Path: "/", MaxAge: maxAge,
		Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
}

func (s *Server) byIP(r *http.Request, action string, max int, per time.Duration) error {
	if !s.limit.allow(action+"|"+clientIP(r, s.cfg.TrustedProxies), max, per) {
		return errLimited
	}
	return nil
}

// byAccount membatasi per akun. Batas dari satu IP jauh lebih kecil daripada batas seluruhnya,
// agar satu orang tidak dapat mengunci akun orang lain.
func (s *Server) byAccount(r *http.Request, action, email string, max, total int, per time.Duration) error {
	key := action + "|" + email
	if !s.limit.allow(key+"|"+clientIP(r, s.cfg.TrustedProxies), max, per) || !s.limit.allow(key, total, per) {
		return errLimited
	}
	return nil
}

// requestEmail selalu memberi jawaban yang sama, terdaftar atau tidak.
func (s *Server) requestEmail(w http.ResponseWriter, r *http.Request) error {
	var in struct{ Email, Purpose string }
	if err := decode(r, &in); err != nil {
		return err
	}
	email, ok := auth.NormalizeEmail(in.Email)
	if !ok {
		return bad("Alamat email tidak valid.")
	}
	switch in.Purpose {
	case store.PurposeSignup, store.PurposeMagic, store.PurposeReset:
	default:
		return bad("Permintaan tidak dikenal.")
	}
	if err := s.byIP(r, "email", 20, time.Hour); err != nil {
		return err
	}
	if err := s.byAccount(r, "email-to", email, 5, 20, time.Hour); err != nil {
		return err
	}
	if err := s.store.EnqueueEmail(r.Context(), store.EmailJob{Kind: in.Purpose, Email: email, English: english(r)}); err != nil {
		return err
	}
	s.wake()
	return writeJSON(w, http.StatusAccepted, map[string]bool{"ok": true})
}

// checkToken tidak menghabiskan token, sehingga pemindai tautan email tidak merusaknya.
func (s *Server) checkToken(w http.ResponseWriter, r *http.Request) error {
	var in struct{ Token string }
	if err := decode(r, &in); err != nil {
		return err
	}
	if err := s.byIP(r, "token", 60, time.Minute); err != nil {
		return err
	}
	a, err := s.store.CheckAuthToken(r.Context(), in.Token)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, a)
}

func (s *Server) completeAuth(w http.ResponseWriter, r *http.Request) error {
	var in struct{ Token, Name, Password string }
	if err := decode(r, &in); err != nil {
		return err
	}
	if err := s.byIP(r, "token", 60, time.Minute); err != nil {
		return err
	}
	a, err := s.store.CheckAuthToken(r.Context(), in.Token)
	if err != nil {
		return err
	}
	var hash string
	if a.Purpose == store.PurposeSignup {
		if in.Name, err = cleanName(in.Name); err != nil {
			return err
		}
	}
	if a.Purpose != store.PurposeMagic {
		if !auth.ValidPassword(in.Password) {
			return bad("Password minimal 10 karakter.")
		}
		if hash, err = auth.HashPassword(r.Context(), in.Password); err != nil {
			return err
		}
	}
	session, err := s.store.CompleteAuth(r.Context(), in.Token, a, in.Name, hash)
	if err != nil {
		return err
	}
	s.hub.recheck() // reset password mengakhiri sesi lain
	return s.startSession(w, r, session)
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) error {
	var in struct{ Email, Password string }
	if err := decode(r, &in); err != nil {
		return err
	}
	wrong := apiError{http.StatusUnauthorized, "Email atau password salah."}
	email, ok := auth.NormalizeEmail(in.Email)
	if !ok || len(in.Password) > auth.MaxPassword*4 {
		return wrong
	}
	if err := s.byIP(r, "login", 30, 5*time.Minute); err != nil {
		return err
	}
	if err := s.byAccount(r, "login-to", email, 10, 100, 15*time.Minute); err != nil {
		return err
	}
	u, err := s.store.UserByEmail(r.Context(), email)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return err
	}
	match, err := auth.VerifyPassword(r.Context(), in.Password, u.PasswordHash)
	if err != nil {
		return err
	}
	if !match {
		return wrong
	}
	session, err := s.store.Login(r.Context(), u)
	if errors.Is(err, store.ErrForbidden) {
		return wrong
	}
	if err != nil {
		return err
	}
	s.limit.reset("login-to|" + email + "|" + clientIP(r, s.cfg.TrustedProxies))
	return s.startSession(w, r, session)
}

// startSession mengakhiri sesi lama di browser ini lalu memasang yang baru.
func (s *Server) startSession(w http.ResponseWriter, r *http.Request, token string) error {
	if c, err := r.Cookie(cookieName); err == nil {
		if err := s.store.Logout(r.Context(), c.Value); err != nil {
			return err
		}
	}
	s.setCookie(w, token, int(store.SessionTTL.Seconds()))
	return writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) error {
	if c, err := r.Cookie(cookieName); err == nil {
		if err := s.store.Logout(r.Context(), c.Value); err != nil {
			return err
		}
	}
	s.hub.recheck()
	s.setCookie(w, "", -1)
	return writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) me(w http.ResponseWriter, r *http.Request, u store.User) error {
	ws, err := s.store.Workspaces(r.Context(), u.ID)
	if err != nil {
		return err
	}
	if v := english(r); v != u.English {
		if err := s.store.SetEnglish(r.Context(), u.ID, v); err != nil {
			return err
		}
	}
	return writeJSON(w, http.StatusOK, map[string]any{"user": u, "workspaces": ws, "push_key": s.pushKey})
}
