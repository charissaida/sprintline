// Package api berisi handler HTTP dan lapisan keamanannya.
package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"mime"
	"net/http"
	"runtime/debug"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"sprintline/internal/config"
	"sprintline/internal/storage"
	"sprintline/internal/store"
)

const (
	cookieName = "__Host-sprintline"
	maxBody    = 128 << 10
)

type Server struct {
	cfg     config.Config
	store   *store.Store
	wake    func()
	limit   *limiter
	hub     *hub
	files   storage.Disk
	pushKey string
	http.Handler
}

// Close memutus koneksi SSE agar aplikasi dapat berhenti dengan cepat.
func (s *Server) Close() { s.hub.close() }

type handler func(http.ResponseWriter, *http.Request) error
type userHandler func(http.ResponseWriter, *http.Request, store.User) error

// apiError adalah kesalahan yang aman ditampilkan ke pengguna.
type apiError struct {
	status  int
	message string
}

func (e apiError) Error() string { return e.message }

func bad(msg string) error { return apiError{http.StatusBadRequest, msg} }

var errLimited = apiError{http.StatusTooManyRequests, "Terlalu banyak percobaan. Coba lagi beberapa menit lagi."}

func New(cfg config.Config, st *store.Store, wake func(), pushKey string, files fs.FS) *Server {
	s := &Server{cfg: cfg, store: st, wake: wake, limit: &limiter{hits: map[string]*window{}}, hub: newHub(), files: storage.New(cfg.FilesDir()), pushKey: pushKey}
	api := http.NewServeMux()
	open := func(p string, h handler) { api.Handle(p, s.wrap(h)) }
	// Semua rute lain memakai private, sehingga login tidak bisa terlupa diperiksa.
	private := func(p string, h userHandler) { api.Handle(p, s.wrap(s.auth(h))) }

	open("GET /api/health", s.health)
	open("POST /api/auth/email", s.requestEmail)
	open("POST /api/auth/check", s.checkToken)
	open("POST /api/auth/complete", s.completeAuth)
	open("POST /api/auth/login", s.login)
	open("POST /api/auth/logout", s.logout)
	open("POST /api/invitations/preview", s.previewInvitation)
	private("POST /api/invitations/accept", s.acceptInvitation)
	private("GET /api/me", s.me)
	private("PATCH /api/me", s.updateMe)
	private("GET /api/notifications", s.notifications)
	private("GET /api/notifications/unread", s.unread)
	private("POST /api/notifications/read", s.readNotifications)
	private("PUT /api/push", s.subscribe)
	private("DELETE /api/push", s.unsubscribe)
	private("POST /api/workspaces", s.createWorkspace)
	private("GET /api/workspaces/{ws}", s.getWorkspace)
	private("PATCH /api/workspaces/{ws}", s.updateWorkspace)
	private("GET /api/workspaces/{ws}/projects", s.listProjects)
	private("POST /api/workspaces/{ws}/projects", s.createProject)
	private("GET /api/projects/{p}", s.getProject)
	private("PATCH /api/projects/{p}", s.updateProject)
	private("DELETE /api/projects/{p}", s.deleteProject)
	private("PUT /api/projects/{p}/members/{user}", s.setProjectMember)
	private("DELETE /api/projects/{p}/members/{user}", s.removeProjectMember)
	private("POST /api/projects/{p}/states", s.saveState)
	private("PUT /api/projects/{p}/states/order", s.orderStates)
	private("PATCH /api/projects/{p}/states/{id}", s.saveState)
	private("DELETE /api/projects/{p}/states/{id}", s.deleteState)
	private("POST /api/projects/{p}/labels", s.saveLabel)
	private("PATCH /api/projects/{p}/labels/{id}", s.saveLabel)
	private("DELETE /api/projects/{p}/labels/{id}", s.deleteLabel)
	private("POST /api/projects/{p}/cycles", s.saveCycle)
	private("PATCH /api/projects/{p}/cycles/{id}", s.saveCycle)
	private("DELETE /api/projects/{p}/cycles/{id}", s.deleteCycle)
	private("POST /api/projects/{p}/modules", s.saveModule)
	private("PATCH /api/projects/{p}/modules/{id}", s.saveModule)
	private("DELETE /api/projects/{p}/modules/{id}", s.deleteModule)
	private("GET /api/projects/{p}/pages", s.listPages)
	private("POST /api/projects/{p}/pages", s.createPage)
	private("GET /api/projects/{p}/pages/{id}", s.getPage)
	private("PATCH /api/projects/{p}/pages/{id}", s.updatePage)
	private("DELETE /api/projects/{p}/pages/{id}", s.deletePage)
	private("POST /api/projects/{p}/views", s.saveView)
	private("PATCH /api/projects/{p}/views/{id}", s.saveView)
	private("DELETE /api/projects/{p}/views/{id}", s.deleteView)
	private("GET /api/projects/{p}/activity", s.activity)
	private("GET /api/projects/{p}/issues", s.listIssues)
	private("POST /api/projects/{p}/issues", s.createIssue)
	private("GET /api/projects/{p}/issues/{number}", s.getIssue)
	private("POST /api/projects/{p}/import", s.importIssues)
	api.Handle("GET /api/projects/{p}/export", s.transfer(s.auth(s.export)))
	private("PATCH /api/projects/{p}/issues/{id}", s.updateIssue)
	private("POST /api/projects/{p}/issues/{id}/move", s.moveIssue)
	private("DELETE /api/projects/{p}/issues/{id}", s.deleteIssue)
	private("GET /api/projects/{p}/issues/{id}/timeline", s.timeline)
	private("POST /api/projects/{p}/issues/{id}/comments", s.createComment)
	private("PATCH /api/projects/{p}/issues/{id}/comments/{comment}", s.updateComment)
	private("DELETE /api/projects/{p}/issues/{id}/comments/{comment}", s.deleteComment)
	private("DELETE /api/projects/{p}/issues/{id}/attachments/{attachment}", s.deleteAttachment)
	api.Handle("POST /api/projects/{p}/issues/{id}/attachments", s.transfer(s.auth(s.upload)))
	api.Handle("GET /api/projects/{p}/attachments/{attachment}", s.transfer(s.auth(s.download)))
	api.Handle("GET /api/projects/{p}/events", s.stream(s.auth(s.events)))
	private("PATCH /api/workspaces/{ws}/members/{user}", s.updateMember)
	private("DELETE /api/workspaces/{ws}/members/{user}", s.removeMember)
	private("POST /api/workspaces/{ws}/invitations", s.createInvitation)
	private("DELETE /api/workspaces/{ws}/invitations/{id}", s.revokeInvitation)
	open("/api/", func(http.ResponseWriter, *http.Request) error { return store.ErrNotFound })

	root := http.NewServeMux()
	// Reverse proxy dapat mengubah Host, jadi alamat publik didaftarkan sebagai asal yang sah.
	csrf := http.NewCrossOriginProtection()
	if err := csrf.AddTrustedOrigin(cfg.BaseURL); err != nil {
		panic(err)
	}
	root.Handle("/api/", csrf.Handler(api))
	root.Handle("/", static(files))
	s.Handler = s.secure(root)
	return s
}

func (s *Server) secure(next http.Handler) http.Handler {
	https := strings.HasPrefix(s.cfg.BaseURL, "https://")
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' data: blob:; font-src 'self'; connect-src 'self'; manifest-src 'self'; worker-src 'self'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		if https {
			h.Set("Strict-Transport-Security", "max-age=31536000")
		}
		defer func() {
			if v := recover(); v != nil {
				slog.Error("panic", "path", r.URL.Path, "value", v, "stack", string(debug.Stack()))
				http.Error(w, "Terjadi kesalahan", http.StatusInternalServerError)
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func (s *Server) wrap(h handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()
		r = r.WithContext(ctx)
		r.Body = http.MaxBytesReader(w, r.Body, maxBody)
		if err := h(w, r); err != nil {
			s.fail(w, r, err)
		}
	})
}

// stream seperti wrap, tetapi tanpa batas waktu untuk koneksi yang tetap terbuka.
func (s *Server) stream(h handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store, no-transform")
		if err := h(w, r); err != nil {
			s.fail(w, r, err)
		}
	})
}

func (s *Server) auth(h userHandler) handler {
	return func(w http.ResponseWriter, r *http.Request) error {
		// PostgreSQL menolak teks seperti ini. Rute tanpa login tidak memakai isi alamatnya.
		if strings.ContainsRune(r.URL.Path, 0) || !utf8.ValidString(r.URL.Path) {
			return store.ErrNotFound
		}
		c, err := r.Cookie(cookieName)
		if err != nil {
			return apiError{http.StatusUnauthorized, "Silakan masuk."}
		}
		u, err := s.store.UserBySession(r.Context(), c.Value)
		if errors.Is(err, store.ErrNotFound) {
			return apiError{http.StatusUnauthorized, "Sesi berakhir. Silakan masuk lagi."}
		}
		if err != nil {
			return err
		}
		return h(w, r, u)
	}
}

func (s *Server) fail(w http.ResponseWriter, r *http.Request, err error) {
	var a apiError
	var invalid store.InvalidError
	var used store.StateUsedError
	switch {
	case errors.As(err, &a):
	case errors.As(err, &invalid):
		a = apiError{http.StatusBadRequest, string(invalid)}
	case errors.As(err, &used):
		a = apiError{http.StatusBadRequest, fmt.Sprintf(translate(r, stateUsed), int(used))}
	case errors.Is(err, store.ErrStale):
		a = apiError{http.StatusConflict, "Data ini sudah berubah sejak Anda membukanya."}
	case errors.Is(err, store.ErrNotFound):
		a = apiError{http.StatusNotFound, "Data tidak ditemukan."}
	case errors.Is(err, store.ErrForbidden):
		a = apiError{http.StatusForbidden, "Anda tidak memiliki izin untuk tindakan ini."}
	case errors.Is(err, store.ErrConflict):
		a = apiError{http.StatusConflict, "Permintaan bentrok dengan data yang sudah ada. Muat ulang halaman."}
	case errors.Is(err, store.ErrLastAdmin):
		a = apiError{http.StatusConflict, "Ruang kerja harus memiliki minimal satu admin."}
	case errors.Is(err, store.ErrInvalidToken):
		a = apiError{http.StatusGone, "Tautan sudah tidak berlaku."}
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled):
		a = apiError{http.StatusServiceUnavailable, "Server sedang sibuk. Coba lagi."}
	default:
		slog.Error("request", "method", r.Method, "route", r.Pattern, "error", err)
		a = apiError{http.StatusInternalServerError, "Terjadi kesalahan di server."}
	}
	writeJSON(w, a.status, map[string]string{"error": translate(r, a.message)})
}

func writeJSON(w http.ResponseWriter, status int, v any) error {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
	return nil
}

func decode(r *http.Request, v any) error {
	if t, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); t != "application/json" {
		return apiError{http.StatusUnsupportedMediaType, "Permintaan harus berupa JSON."}
	}
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			return apiError{http.StatusRequestEntityTooLarge, "Permintaan terlalu besar."}
		}
		return bad("Format permintaan tidak valid.")
	}
	// PostgreSQL menolak karakter NUL di dalam teks.
	if bytes.Contains(raw, []byte(`\u0000`)) {
		return bad("Teks mengandung karakter yang tidak diizinkan.")
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil || d.More() {
		return bad("Format permintaan tidak valid.")
	}
	return nil
}

// cleanName membuang spasi tepi dan menolak karakter kontrol serta pengubah arah teks.
func cleanName(s string) (string, error) {
	s = strings.TrimSpace(s)
	n := utf8.RuneCountInString(s)
	if n < 1 || n > 80 || !utf8.ValidString(s) {
		return "", bad("Nama harus 1-80 karakter.")
	}
	for _, r := range s {
		if unicode.IsControl(r) || r == '\u2028' || r == '\u2029' || unicode.Is(unicode.Bidi_Control, r) {
			return "", bad("Nama mengandung karakter yang tidak diizinkan.")
		}
	}
	return s, nil
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) error {
	if err := s.store.Ping(r.Context()); err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
