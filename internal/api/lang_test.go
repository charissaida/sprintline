package api

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"sprintline/internal/store"
)

// Setiap pesan yang dapat dilihat pengguna harus punya terjemahan.
func TestMessagesTranslated(t *testing.T) {
	pattern := regexp.MustCompile(`(?:bad\(|InvalidError\(|apiError\{http\.Status\w+, )"([^"]+)"`)
	found := map[string]bool{stateUsed: true}
	for _, dir := range []string{".", "../store"} {
		files, _ := filepath.Glob(filepath.Join(dir, "*.go"))
		for _, f := range files {
			src, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			for _, m := range pattern.FindAllStringSubmatch(string(src), -1) {
				found[m[1]] = true
			}
		}
	}
	for m := range found {
		if messagesEN[m] == "" {
			t.Errorf("belum diterjemahkan: %s", m)
		}
	}
	for m := range messagesEN {
		if !found[m] {
			t.Errorf("tidak dipakai lagi: %s", m)
		}
	}
}

func TestEnglish(t *testing.T) {
	each(t, func(t *testing.T, e *env) {
		en := []string{"Accept-Language", "en"}
		if r := e.want(e.anon().do("GET", "/api/me", nil, en...), 401); !strings.Contains(r.body, "Please sign in.") {
			t.Error(r.body)
		}
		if r := e.want(e.anon().do("GET", "/api/me", nil), 401); !strings.Contains(r.body, "Silakan masuk.") {
			t.Error(r.body)
		}

		a := e.signup("ani")
		ws := a.workspace("Tim")
		for _, c := range []struct {
			hdr          []string
			state, title string
		}{{en, "In progress", "Invitation to join Sprintline"}, {nil, "Dikerjakan", "Undangan bergabung di Sprintline"}} {
			id := store.NewID()
			e.want(a.do("POST", "/api/workspaces/"+ws+"/projects", map[string]any{"id": id, "name": "Kasir", "network_type": "public"}, c.hdr...), 201)
			if r := e.want(a.do("GET", "/api/projects/"+id, nil), 200); !strings.Contains(r.body, `"`+c.state+`"`) {
				t.Errorf("status %q tidak ada: %s", c.state, r.body)
			}
			e.want(a.do("POST", "/api/workspaces/"+ws+"/invitations", map[string]any{"email": "budi@contoh.id", "role": "member"}, c.hdr...), 201)
			e.drain()
			if got := e.mail.sent[len(e.mail.sent)-1]; got.subject != c.title || strings.Contains(got.body, "%!") {
				t.Errorf("email: %+v", got)
			}
		}
		for _, kind := range []string{"signup", "magic", "reset"} {
			e.want(a.do("POST", "/api/auth/email", map[string]string{"email": a.email, "purpose": kind}, en...), 202)
			e.drain()
			if got := e.mail.sent[len(e.mail.sent)-1]; !strings.Contains(got.body, "https://sprintline.test/") || strings.Contains(got.body, "%!") || strings.Contains(got.body, "Abaikan") {
				t.Errorf("%s: %+v", kind, got)
			}
		}
	})
}
