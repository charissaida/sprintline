package api

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strings"
	"time"
	"unicode"

	"sprintline/internal/store"
)

const (
	maxFile  = 10 << 20
	fileTime = 5 * time.Minute
)

// Hanya jenis ini yang ditampilkan di browser. Sisanya selalu diunduh.
var imageTypes = map[string]bool{"image/png": true, "image/jpeg": true, "image/gif": true, "image/webp": true}

// transfer seperti wrap, tetapi dengan waktu dan ukuran yang cukup untuk berkas.
func (s *Server) transfer(h handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		ctx, cancel := context.WithTimeout(r.Context(), fileTime)
		defer cancel()
		rc := http.NewResponseController(w)
		rc.SetReadDeadline(time.Now().Add(fileTime))
		rc.SetWriteDeadline(time.Now().Add(fileTime + 30*time.Second))
		r.Body = http.MaxBytesReader(w, r.Body, maxFile)
		if err := h(w, r.WithContext(ctx)); err != nil {
			s.fail(w, r, err)
		}
	})
}

func (s *Server) timeline(w http.ResponseWriter, r *http.Request, u store.User) error {
	t, err := s.store.Timeline(r.Context(), u.ID, r.PathValue("p"), r.PathValue("id"))
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, t)
}

func (s *Server) activity(w http.ResponseWriter, r *http.Request, u store.User) error {
	list, err := s.store.Activity(r.Context(), u.ID, r.PathValue("p"))
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, list)
}

func (s *Server) timelineChanged(r *http.Request) {
	s.hub.publish(r.PathValue("p"), "timeline", map[string]string{"id": r.PathValue("id")})
}

func commentBody(v string) (string, error) {
	if tooLong(v) {
		return "", bad("Komentar terlalu panjang.")
	}
	if v = cleanHTML(v); v == "" {
		return "", bad("Komentar tidak boleh kosong.")
	}
	return v, nil
}

func (s *Server) createComment(w http.ResponseWriter, r *http.Request, u store.User) error {
	var in struct{ ID, Body string }
	if err := decode(r, &in); err != nil {
		return err
	}
	if !store.ValidID(in.ID) {
		return bad("ID tidak valid.")
	}
	body, err := commentBody(in.Body)
	if err != nil {
		return err
	}
	if !s.limit.allow("comment|"+u.ID, 60, 10*time.Minute) {
		return errLimited
	}
	c, err := s.store.CreateComment(r.Context(), u.ID, r.PathValue("p"), r.PathValue("id"), in.ID, body)
	if err != nil {
		return err
	}
	s.timelineChanged(r)
	s.hub.notify(c.Notified)
	return writeJSON(w, http.StatusCreated, c)
}

func (s *Server) updateComment(w http.ResponseWriter, r *http.Request, u store.User) error {
	var in struct {
		Version int
		Body    string
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	body, err := commentBody(in.Body)
	if err != nil {
		return err
	}
	c, err := s.store.UpdateComment(r.Context(), u.ID, r.PathValue("p"), r.PathValue("id"), r.PathValue("comment"), in.Version, body)
	if err != nil {
		return err
	}
	s.timelineChanged(r)
	s.hub.notify(c.Notified)
	return writeJSON(w, http.StatusOK, c)
}

func (s *Server) deleteComment(w http.ResponseWriter, r *http.Request, u store.User) error {
	err := s.store.DeleteComment(r.Context(), u.ID, r.PathValue("p"), r.PathValue("id"), r.PathValue("comment"))
	if err == nil {
		s.timelineChanged(r)
	}
	return noContent(w, err)
}

// upload menerima isi berkas langsung sebagai badan permintaan. Nama dan ID ada di alamatnya.
func (s *Server) upload(w http.ResponseWriter, r *http.Request, u store.User) error {
	p, issue, id := r.PathValue("p"), r.PathValue("id"), r.URL.Query().Get("id")
	if !store.ValidID(id) {
		return bad("ID tidak valid.")
	}
	if err := s.store.CanAttach(r.Context(), u.ID, p, issue, max(r.ContentLength, 0)); err != nil {
		return err
	}
	if !s.limit.allow("upload|"+u.ID, 100, 10*time.Minute) {
		return errLimited
	}
	head := make([]byte, 512)
	n, err := io.ReadFull(r.Body, head)
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return bad("Berkas tidak diterima dengan lengkap. Coba lagi.")
	}
	// Jenis ditentukan dari isi, bukan dari nama atau pengakuan browser.
	kind := http.DetectContentType(head[:n])
	if !imageTypes[kind] {
		kind = "application/octet-stream"
	}
	key := rand.Text()
	size, err := s.files.Save(key, io.MultiReader(bytes.NewReader(head[:n]), r.Body))
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			return apiError{http.StatusRequestEntityTooLarge, "Ukuran berkas maksimal 10 MB."}
		}
		if r.Context().Err() != nil || errors.Is(err, io.ErrUnexpectedEOF) {
			return bad("Berkas tidak diterima dengan lengkap. Coba lagi.")
		}
		return err
	}
	a, added, err := s.store.AddAttachment(r.Context(), u.ID, p, issue,
		store.Attachment{ID: id, Name: fileName(r.URL.Query().Get("name")), Type: kind, Size: size, Key: key})
	if !added {
		if err := s.files.Delete(key); err != nil {
			slog.Error("menghapus berkas", "error", err)
		}
	}
	if err != nil {
		return err
	}
	s.timelineChanged(r)
	return writeJSON(w, http.StatusCreated, a)
}

// fileName hanya untuk ditampilkan dan diunduh, tidak pernah menjadi nama di disk.
func fileName(s string) string {
	s = s[strings.LastIndexAny(s, `/\`)+1:]
	s = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == '\u2028' || r == '\u2029' || r == unicode.ReplacementChar || unicode.Is(unicode.Bidi_Control, r) {
			return -1
		}
		return r
	}, s))
	if v := []rune(s); len(v) > 150 { // akhiran dipertahankan agar jenis berkas tetap dikenali
		s = string(v[:130]) + string(v[len(v)-20:])
	}
	if s == "" {
		return "file"
	}
	return s
}

func (s *Server) download(w http.ResponseWriter, r *http.Request, u store.User) error {
	a, err := s.store.Attachment(r.Context(), u.ID, r.PathValue("p"), r.PathValue("attachment"))
	if err != nil {
		return err
	}
	f, err := s.files.Open(a.Key)
	if err != nil {
		slog.Error("lampiran hilang dari disk", "id", a.ID, "error", err)
		return store.ErrNotFound
	}
	defer f.Close()
	show := "attachment"
	if imageTypes[a.Type] {
		show = "inline"
	}
	w.Header().Set("Content-Type", a.Type)
	w.Header().Set("Content-Disposition", mime.FormatMediaType(show, map[string]string{"filename": a.Name}))
	http.ServeContent(w, r, "", time.Time{}, f)
	return nil
}

func (s *Server) deleteAttachment(w http.ResponseWriter, r *http.Request, u store.User) error {
	err := s.store.DeleteAttachment(r.Context(), u.ID, r.PathValue("p"), r.PathValue("id"), r.PathValue("attachment"))
	if err == nil {
		s.wake()
		s.timelineChanged(r)
	}
	return noContent(w, err)
}
