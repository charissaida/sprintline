package api

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"

	"sprintline/internal/push"
	"sprintline/internal/store"
)

type fakePush struct {
	mu   sync.Mutex
	sent []string // endpoint dan isi
	err  error
}

func (f *fakePush) Send(_ context.Context, v push.Subscription, message []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, v.Endpoint+" "+string(message))
	return f.err
}

func (c *client) notes() []store.Notification {
	c.e.t.Helper()
	list := parse[[]store.Notification](c.e, c.e.want(c.do("GET", "/api/notifications", nil), 200))
	unread := 0
	for _, n := range list {
		if !n.Read {
			unread++
		}
	}
	if r := c.e.want(c.do("GET", "/api/notifications/unread", nil), 200); r.body != fmt.Sprintf("{\"unread\":%d}\n", unread) {
		c.e.t.Fatalf("jumlah belum dibaca %s, daftar %d", r.body, unread)
	}
	return list
}

func (c *client) kinds() string {
	c.e.t.Helper()
	out := []string{}
	for _, n := range c.notes() {
		if !n.Read {
			out = append(out, n.Type)
		}
	}
	return strings.Join(out, ",")
}

func (c *client) readAll() {
	c.e.t.Helper()
	c.e.want(c.do("POST", "/api/notifications/read", obj{}), 204)
}

func (c *client) comment(q, body string) string {
	c.e.t.Helper()
	return parse[store.Comment](c.e, c.e.want(c.do("POST", q+"/comments", obj{"id": store.NewID(), "body": body}), 201)).ID
}

func tag(c *client) string { return `<span data-mention="` + c.id + `">@x</span>` }

// due membuat semua job tertunda dikerjakan sekarang.
func (e *env) due() {
	e.t.Helper()
	if _, err := e.raw.Exec("UPDATE jobs SET run_at = 0 WHERE finished_at IS NULL"); err != nil {
		e.t.Fatal(err)
	}
	e.drain()
}

func (e *env) age() {
	e.t.Helper()
	if _, err := e.raw.Exec("UPDATE notifications SET created_at = created_at - 600000"); err != nil {
		e.t.Fatal(err)
	}
}

func TestNotifications(t *testing.T) {
	each(t, func(t *testing.T, e *env) {
		a, b, c := e.signup("ani"), e.signup("budi"), e.signup("citra")
		ws := a.workspace("tim")
		b.join(a, ws, "member")
		c.join(a, ws, "guest") // tanpa akses ke proyek
		p := a.project(ws, "Sprintline", "public")

		v := a.issue(p, obj{"title": "satu", "assignees": []string{a.id, b.id}, "description": "<p>" + tag(b) + tag(c) + tag(a) + "</p>"})
		if a.kinds() != "" || c.kinds() != "" || b.kinds() != "assigned" {
			t.Fatalf("a=%s b=%s c=%s", a.kinds(), b.kinds(), c.kinds())
		}
		if n := b.notes()[0]; n.Actor != "ani" || n.Title != "satu" || n.Number != 1 || n.Workspace != "tim" || n.IssueID != v.ID {
			t.Fatalf("%+v", n)
		}
		q := "/api/projects/" + p + "/issues/" + v.ID
		if a.timeline(q); !strings.Contains(v.Description, tag(b)) {
			t.Fatalf("sebutan hilang: %s", v.Description)
		}
		b.readAll()

		// Pengikut diberi tahu, sebutan menang atas komentar, pelaku tidak pernah.
		id := b.comment(q, "<p>halo</p>")
		if a.kinds() != "comment" || b.kinds() != "" {
			t.Fatalf("a=%s b=%s", a.kinds(), b.kinds())
		}
		b.comment(q, "<p>"+tag(a)+tag(a)+"</p>")
		if a.kinds() != "mention,comment" {
			t.Fatal(a.kinds())
		}
		a.readAll()
		// Mengubah komentar hanya memberi tahu yang baru disebut.
		e.want(b.do("PATCH", q+"/comments/"+id, obj{"version": 1, "body": "<p>halo " + tag(a) + "</p>"}), 200)
		e.want(b.do("PATCH", q+"/comments/"+id, obj{"version": 2, "body": "<p>halo lagi " + tag(a) + "</p>"}), 200)
		if a.kinds() != "mention" {
			t.Fatal(a.kinds())
		}
		e.want(b.do("DELETE", q+"/comments/"+id, nil), 204)
		if a.kinds() != "" || len(a.notes()) != 1 {
			t.Fatal("notifikasi komentar yang dihapus tertinggal")
		}
		// Penugasan bolak-balik tidak menumpuk selama belum dibaca.
		for i, who := range [][]string{{}, {b.id}, {}, {b.id}} {
			e.want(a.do("PATCH", q, obj{"version": i + 1, "assignees": who}), 200)
		}
		if b.kinds() != "assigned" {
			t.Fatal(b.kinds())
		}
		// Teks yang meniru sebutan tidak dihitung.
		a.issue(p, obj{"title": "dua", "description": `<p>&lt;span data-mention="` + b.id + `"&gt;</p><p data-mention="` + b.id + `">x</p><span data-mention="x" onclick="y">z</span>`})
		if b.kinds() != "assigned" {
			t.Fatal("sebutan palsu diterima")
		}

		// Menandai satu tugas tidak menyentuh tugas lain atau milik orang lain.
		w := a.issue(p, obj{"title": "tiga", "assignees": []string{b.id}})
		e.want(a.do("POST", "/api/notifications/read", obj{"issue_id": w.ID}), 204)
		if b.kinds() != "assigned,assigned" {
			t.Fatal(b.kinds())
		}
		e.want(b.do("POST", "/api/notifications/read", obj{"issue_id": w.ID}), 204)
		if b.kinds() != "assigned" || b.notes()[0].Read != true {
			t.Fatal(b.kinds())
		}
		e.want(b.do("POST", "/api/notifications/read", obj{"until": 1}), 204)
		if b.kinds() != "assigned" {
			t.Fatal("yang belum dilihat ikut ditandai")
		}

		// Akses dicabut: daftar dan jumlah langsung kosong. Akses kembali: muncul lagi.
		e.want(a.do("PATCH", "/api/projects/"+p, obj{"name": "Sprintline", "identifier": "SPR", "description": "", "network_type": "private"}), 204)
		if len(b.notes()) != 0 {
			t.Fatal("proyek privat bocor")
		}
		e.want(a.do("PUT", "/api/projects/"+p+"/members/"+b.id, obj{"role": "guest"}), 204)
		if len(b.notes()) == 0 {
			t.Fatal("anggota proyek tidak melihat notifikasinya")
		}
		e.want(a.do("DELETE", "/api/workspaces/"+ws+"/members/"+b.id, nil), 204)
		if len(b.notes()) != 0 {
			t.Fatal("notifikasi bocor setelah dikeluarkan")
		}
		a.comment(q, "<p>"+tag(b)+"</p>")
		if n := e.count("SELECT COUNT(*) FROM notifications WHERE type = 'mention' AND user_id = '" + b.id + "'"); n != 0 {
			t.Fatal("orang luar diberi tahu", n)
		}
		e.want(e.anon().do("GET", "/api/notifications", nil), 401)
	})
}

func TestDigestEmail(t *testing.T) {
	each(t, func(t *testing.T, e *env) {
		a, b := e.signup("ani"), e.signup("budi")
		ws := a.workspace("tim")
		b.join(a, ws, "member")
		p := a.project(ws, "Sprintline", "public")
		emails := func() (out []mail) {
			for _, m := range e.mail.sent {
				if m.to == b.email && !strings.Contains(m.body, "/verify#") {
					out = append(out, m)
				}
			}
			return out
		}
		v := a.issue(p, obj{"title": "Cetak struk", "assignees": []string{b.id}})
		q := "/api/projects/" + p + "/issues/" + v.ID
		e.drain()
		if len(emails()) != 0 {
			t.Fatal("dikirim terlalu cepat")
		}
		a.comment(q, "<p>x</p>")
		e.age()
		e.due() // dua job, satu email
		if m := emails(); len(m) != 1 || !strings.Contains(m[0].body, "ani menugaskan SPR-1 kepada Anda\nCetak struk\nhttps://sprintline.test/w/tim/SPR/1") || !strings.Contains(m[0].body, "ani berkomentar di SPR-1") {
			t.Fatalf("%+v", m)
		}
		// Yang sudah dibaca tidak diemail.
		a.comment(q, "<p>y</p>")
		b.readAll()
		e.age()
		e.due()
		if len(emails()) != 1 {
			t.Fatal("yang sudah dibaca tetap diemail")
		}
		// Bahasa mengikuti yang terakhir dipakai, dan email dapat dimatikan.
		e.want(b.do("GET", "/api/me", nil, "Accept-Language", "en"), 200)
		a.comment(q, "<p>z</p>")
		e.age()
		e.due()
		if m := emails(); len(m) != 2 || !strings.Contains(m[1].body, "ani commented on SPR-1") || m[1].subject != "New notifications in Sprintline" {
			t.Fatalf("%+v", m)
		}
		e.want(b.do("PATCH", "/api/me", obj{"email_off": true}), 204)
		if r := b.do("GET", "/api/me", nil); !strings.Contains(r.body, `"email_off":true`) {
			t.Fatal(r.body)
		}
		a.comment(q, "<p>w</p>")
		e.age()
		e.due()
		if len(emails()) != 2 {
			t.Fatal("email tetap dikirim setelah dimatikan")
		}
	})
}

func TestPush(t *testing.T) {
	each(t, func(t *testing.T, e *env) {
		a, b := e.signup("ani"), e.signup("budi")
		ws := a.workspace("tim")
		b.join(a, ws, "member")
		p := a.project(ws, "Sprintline", "public")
		v := a.issue(p, obj{"title": "Cetak struk", "assignees": []string{b.id}})
		q := "/api/projects/" + p + "/issues/" + v.ID
		device := func(n int) obj {
			return obj{"endpoint": fmt.Sprintf("https://push.example.net/%d", n), "auth": "BTBZMqHH6r4Tts7J_aSIgg",
				"p256dh": "BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4"}
		}
		send := func() []string {
			t.Helper()
			e.push.sent = nil
			a.comment(q, "<p>x</p>")
			e.due()
			return e.push.sent
		}
		for _, bad := range []obj{{}, {"endpoint": "http://127.0.0.1/x"}, {"endpoint": "https://x.test/", "p256dh": "a", "auth": "b"}} {
			e.want(b.do("PUT", "/api/push", bad), 400)
		}
		for range 2 {
			e.want(b.do("PUT", "/api/push", device(1)), 204)
		}
		got := send()
		if len(got) != 1 || got[0] != `https://push.example.net/1 {"body":"Cetak struk","tag":"`+v.ID+`","title":"ani berkomentar di SPR-1","url":"/w/tim/SPR/1"}` {
			t.Fatal(got)
		}
		// Sudah dibaca sebelum terkirim.
		e.push.sent = nil
		a.comment(q, "<p>x</p>")
		b.readAll()
		e.due()
		if len(e.push.sent) != 0 {
			t.Fatal("yang sudah dibaca tetap dikirim")
		}
		// Orang lain masuk di perangkat yang sama: perangkatnya berpindah.
		e.want(a.do("PUT", "/api/push", device(1)), 204)
		if got := send(); len(got) != 0 {
			t.Fatal("terkirim ke pemilik lama", got)
		}
		e.want(b.do("DELETE", "/api/push", device(1)), 400) // kolom asing
		e.want(b.do("DELETE", "/api/push", obj{"endpoint": device(1)["endpoint"]}), 204)
		if e.count("SELECT COUNT(*) FROM push_subscriptions") != 1 {
			t.Fatal("perangkat orang lain dapat dihapus")
		}
		// Langganan mati dihapus, gangguan sementara dicoba lagi.
		e.want(b.do("PUT", "/api/push", device(2)), 204)
		e.push.err = fmt.Errorf("sibuk")
		send()
		if e.count("SELECT COUNT(*) FROM jobs WHERE type = 'push' AND finished_at IS NULL") != 1 {
			t.Fatal("tidak dijadwalkan ulang")
		}
		e.push.err = push.ErrGone
		e.due()
		if e.count("SELECT COUNT(*) FROM push_subscriptions WHERE user_id = '"+b.id+"'") != 0 {
			t.Fatal("langganan mati tertinggal")
		}
		e.push.err = nil
		// Keluar menghentikan push ke perangkat itu, dan reset password menghentikan semuanya.
		other := e.anon()
		e.want(other.do("POST", "/api/auth/login", obj{"email": b.email, "password": password}), 200)
		e.want(other.do("PUT", "/api/push", device(3)), 204)
		e.want(b.do("PUT", "/api/push", device(4)), 204)
		if got := send(); len(got) != 2 {
			t.Fatal(got)
		}
		e.want(other.do("POST", "/api/auth/logout", obj{}), 200)
		if got := send(); len(got) != 1 {
			t.Fatal(got)
		}
		token := e.emailToken(b.email, "reset")
		e.want(e.anon().do("POST", "/api/auth/complete", obj{"token": token, "password": password}), 200)
		if got := send(); len(got) != 0 {
			t.Fatal(got)
		}
		// Banyak perangkat sekaligus: batasnya tetap berlaku.
		race(14, func(i int) int {
			d := e.anon()
			d.do("POST", "/api/auth/login", obj{"email": a.email, "password": password})
			return d.do("PUT", "/api/push", device(100+i)).status
		})
		if n := e.count("SELECT COUNT(*) FROM push_subscriptions"); n > 10 || n < 9 {
			t.Fatal("jumlah perangkat", n)
		}
	})
}

// Komentar serentak: setiap komentar menghasilkan tepat satu notifikasi per pengikut.
func TestRaceNotifications(t *testing.T) {
	each(t, func(t *testing.T, e *env) {
		a, b := e.signup("ani"), e.signup("budi")
		ws := a.workspace("tim")
		b.join(a, ws, "member")
		p := a.project(ws, "Sprintline", "public")
		v := a.issue(p, obj{"title": "x"})
		q := "/api/projects/" + p + "/issues/" + v.ID
		stream, stop := a.listen(p)
		defer stop()
		next(t, stream)
		id := store.NewID()
		got := race(20, func(i int) int {
			body := obj{"id": store.NewID(), "body": "<p>" + tag(a) + "</p>"}
			if i < 10 { // pengiriman ulang
				body["id"] = id
			}
			return b.do("POST", q+"/comments", body).status
		})
		if n := e.count("SELECT COUNT(*) FROM notifications"); got[201] != 20 || n != 11 {
			t.Fatal(got, n)
		}
		for i := 0; ; i++ {
			if strings.HasPrefix(next(t, stream), "notify") {
				break
			}
			if i > 40 {
				t.Fatal("tidak ada pemberitahuan langsung")
			}
		}
	})
}
