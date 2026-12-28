package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"sync"
	"time"

	"sprintline/internal/store"
)

// hub meneruskan perubahan proyek ke browser yang sedang membukanya.
type hub struct {
	mu     sync.Mutex
	subs   map[*subscriber]struct{}
	closed bool
}

type subscriber struct {
	project, user string
	events        chan []byte
	recheck       chan struct{}
	gone          chan struct{} // ditutup jika terlalu lambat atau server berhenti
}

const (
	maxStreamsPerUser = 12
	heartbeat         = 15 * time.Second
)

func newHub() *hub { return &hub{subs: map[*subscriber]struct{}{}} }

func (h *hub) subscribe(project, user string) *subscriber {
	h.mu.Lock()
	defer h.mu.Unlock()
	n := 0
	for s := range h.subs {
		if s.user == user {
			n++
		}
	}
	if h.closed || n >= maxStreamsPerUser {
		return nil
	}
	s := &subscriber{project, user, make(chan []byte, 64), make(chan struct{}, 1), make(chan struct{})}
	h.subs[s] = struct{}{}
	return s
}

func (h *hub) unsubscribe(s *subscriber) {
	h.mu.Lock()
	h.drop(s)
	h.mu.Unlock()
}

func (h *hub) drop(s *subscriber) {
	if _, ok := h.subs[s]; ok {
		delete(h.subs, s)
		close(s.gone)
	}
}

func (h *hub) publish(project, event string, v any) {
	h.send(event, v, func(s *subscriber) bool { return s.project == project })
}

// notify memberi tahu penerima notifikasi, proyek apa pun yang sedang mereka buka.
func (h *hub) notify(users []string) {
	if len(users) > 0 {
		h.send("notify", struct{}{}, func(s *subscriber) bool { return slices.Contains(users, s.user) })
	}
}

func (h *hub) send(event string, v any, to func(*subscriber) bool) {
	data, err := json.Marshal(v)
	if err != nil {
		return
	}
	msg := fmt.Appendf(nil, "event: %s\ndata: %s\n\n", event, data)
	h.mu.Lock()
	defer h.mu.Unlock()
	for s := range h.subs {
		if !to(s) {
			continue
		}
		select {
		case s.events <- msg:
		default: // browser akan menyambung lagi dan memuat ulang datanya
			h.drop(s)
		}
	}
}

// recheck memeriksa ulang akses semua koneksi, misalnya setelah anggota dikeluarkan.
func (h *hub) recheck() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for s := range h.subs {
		select {
		case s.recheck <- struct{}{}:
		default:
		}
	}
}

func (h *hub) close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.closed = true
	for s := range h.subs {
		h.drop(s)
	}
}

func (s *Server) events(w http.ResponseWriter, r *http.Request, u store.User) error {
	id := r.PathValue("p")
	if _, err := s.store.Project(r.Context(), u.ID, id); err != nil {
		return err
	}
	sub := s.hub.subscribe(id, u.ID)
	if sub == nil {
		return errLimited
	}
	defer s.hub.unsubscribe(sub)
	cookie, _ := r.Cookie(cookieName)
	allowed := func() bool {
		if _, err := s.store.UserBySession(r.Context(), cookie.Value); err != nil {
			return false
		}
		_, err := s.store.Project(r.Context(), u.ID, id)
		return err == nil
	}
	rc := http.NewResponseController(w)
	rc.SetReadDeadline(time.Time{}) // batas waktu server tidak berlaku untuk koneksi ini
	send := func(msg []byte) bool {
		rc.SetWriteDeadline(time.Now().Add(10 * time.Second))
		if _, err := w.Write(msg); err != nil {
			return false
		}
		return rc.Flush() == nil
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("X-Accel-Buffering", "no")
	// Akses diperiksa lagi setelah berlangganan, agar pencabutan di sela keduanya tidak terlewat.
	if !allowed() || !send([]byte("retry: 3000\nevent: ready\ndata: {}\n\n")) {
		return nil
	}
	tick := time.NewTicker(heartbeat)
	defer tick.Stop()
	for {
		select {
		case <-r.Context().Done():
			return nil
		case <-sub.gone:
			return nil
		case msg := <-sub.events:
			if !send(msg) {
				return nil
			}
		case <-sub.recheck:
			if !allowed() {
				return nil
			}
		case <-tick.C:
			if !allowed() || !send([]byte(": ok\n\n")) {
				return nil
			}
		}
	}
}
