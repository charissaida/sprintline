package api

import (
	"context"
	"net/http/httptest"
	"net/netip"
	"regexp"
	"strings"
	"testing"

	"sprintline/internal/store"
)

func TestRaceTokenUsedOnce(t *testing.T) {
	each(t, func(t *testing.T, e *env) {
		for _, purpose := range []string{"signup", "magic", "reset"} {
			email := "ani@contoh.id"
			token := e.emailToken(email, purpose)
			before := e.count("SELECT COUNT(*) FROM users")
			got := race(20, func(int) int {
				return e.anon().do("POST", "/api/auth/complete", obj{"token": token, "name": "Ani", "password": password}).status
			})
			if got[200] != 1 || got[410] != 19 {
				t.Fatalf("%s: %v", purpose, got)
			}
			if purpose == "signup" && e.count("SELECT COUNT(*) FROM users") != before+1 {
				t.Fatal("pengguna ganda")
			}
		}
	})
}

func TestRaceTwoSignupTokensOneAccount(t *testing.T) {
	each(t, func(t *testing.T, e *env) {
		a, b := e.emailToken("budi@contoh.id", "signup"), e.emailToken("budi@contoh.id", "signup")
		got := race(2, func(i int) int {
			return e.anon().do("POST", "/api/auth/complete", obj{"token": []string{a, b}[i], "name": "Budi", "password": password}).status
		})
		if got[200] != 1 || got[410] != 1 {
			t.Fatal(got)
		}
	})
}

func TestRaceLastAdmin(t *testing.T) {
	each(t, func(t *testing.T, e *env) {
		a, b := e.signup("ani"), e.signup("budi")
		for i := range 15 {
			ws := a.workspace("tim-" + string(rune('a'+i)))
			b.do("POST", "/api/invitations/accept", obj{"token": a.link(ws, "member", 1)})
			e.want(a.do("PATCH", "/api/workspaces/"+ws+"/members/"+b.id, obj{"role": "admin"}), 204)
			got := race(2, func(n int) int {
				if n == 0 {
					return a.do("DELETE", "/api/workspaces/"+ws+"/members/"+b.id, nil).status
				}
				if i%2 == 0 {
					return b.do("PATCH", "/api/workspaces/"+ws+"/members/"+a.id, obj{"role": "guest"}).status
				}
				return b.do("DELETE", "/api/workspaces/"+ws+"/members/"+a.id, nil).status
			})
			n := e.count("SELECT COUNT(*) FROM workspace_members WHERE role = 'admin' AND workspace_id = '" + ws + "'")
			if n != 1 || got[204] != 1 {
				t.Fatalf("admin tersisa %d, status %v", n, got)
			}
		}
		// Keduanya keluar bersamaan: tetap harus tersisa satu.
		ws := a.workspace("tim-keluar")
		b.do("POST", "/api/invitations/accept", obj{"token": a.link(ws, "member", 1)})
		e.want(a.do("PATCH", "/api/workspaces/"+ws+"/members/"+b.id, obj{"role": "admin"}), 204)
		got := race(2, func(n int) int {
			c := []*client{a, b}[n]
			return c.do("DELETE", "/api/workspaces/"+ws+"/members/"+c.id, nil).status
		})
		if got[204] != 1 || got[409] != 1 {
			t.Fatal(got)
		}
	})
}

func TestRaceInviteQuota(t *testing.T) {
	each(t, func(t *testing.T, e *env) {
		admin := e.signup("admin")
		ws := admin.workspace("kuota")
		var users []*client
		for i := range 12 {
			users = append(users, e.signup("u"+string(rune('a'+i))))
		}
		token := admin.link(ws, "member", 5)
		got := race(24, func(i int) int { // tiap pengguna mengklik dua kali
			return (&client{e: e, cookie: users[i%12].cookie}).do("POST", "/api/invitations/accept", obj{"token": token}).status
		})
		members := e.count("SELECT COUNT(*) FROM workspace_members WHERE workspace_id = '" + ws + "'")
		used := e.count("SELECT use_count FROM invitations")
		if members != 6 || used != 5 || got[200] < 5 || got[500] > 0 {
			t.Fatalf("anggota %d, terpakai %d, status %v", members, used, got)
		}
	})
}

func TestRaceCreateWorkspace(t *testing.T) {
	each(t, func(t *testing.T, e *env) {
		a, b := e.signup("ani"), e.signup("budi")
		body := obj{"id": store.NewID(), "name": "Tim"}
		got := race(10, func(int) int { return (&client{e: e, cookie: a.cookie}).do("POST", "/api/workspaces", body).status })
		if got[201] != 10 || e.count("SELECT COUNT(*) FROM workspaces") != 1 {
			t.Fatal(got)
		}
		// ID milik orang lain tidak boleh menimpa maupun membuka datanya.
		r := e.want(b.do("POST", "/api/workspaces", body), 409)
		if strings.Contains(r.body, body["id"].(string)) {
			t.Fatal(r.body)
		}
	})
}

var slugOK = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,38}[a-z0-9]$`)

func TestRaceSameWorkspaceName(t *testing.T) {
	each(t, func(t *testing.T, e *env) {
		a := e.signup("ani")
		got := race(12, func(int) int {
			return (&client{e: e, cookie: a.cookie}).do("POST", "/api/workspaces", obj{"id": store.NewID(), "name": "Tim Produk"}).status
		})
		if got[201] != 12 || e.count("SELECT COUNT(DISTINCT slug) FROM workspaces") != 12 {
			t.Fatal(got)
		}
		for name, want := range map[string]string{"Café Été": "cafe-ete", "東京": "tim", "A": "tim-a", " --Tim & Co!-- ": "tim-co",
			strings.Repeat("ab ", 26): "ab-ab-ab-ab-ab-ab-ab-ab-ab-ab-ab-a"} {
			id := store.NewID()
			e.want((&client{e: e, cookie: e.signup("u" + id[30:]).cookie}).do("POST", "/api/workspaces", obj{"id": id, "name": name}), 201)
			var slug string
			e.raw.QueryRow("SELECT slug FROM workspaces WHERE id = '" + id + "'").Scan(&slug)
			if slug != want {
				t.Errorf("%q menjadi %q, seharusnya %q", name, slug, want)
			}
		}
	})
}

func TestRaceJobClaimedOnce(t *testing.T) {
	each(t, func(t *testing.T, e *env) {
		ctx := context.Background()
		for i := range 30 {
			e.store.EnqueueEmail(ctx, store.EmailJob{Kind: "signup", Email: string(rune('a'+i%26)) + "@contoh.id"})
		}
		race(6, func(int) int { e.drain(); return 0 })
		if len(e.mail.sent) != 30 {
			t.Fatalf("terkirim %d", len(e.mail.sent))
		}
	})
}

func TestRaceLoginDuringReset(t *testing.T) {
	each(t, func(t *testing.T, e *env) {
		a := e.signup("ani")
		old, _ := e.store.UserByEmail(context.Background(), a.email)
		token := e.emailToken(a.email, "reset")
		race(9, func(i int) int {
			if i == 0 {
				return e.anon().do("POST", "/api/auth/complete", obj{"token": token, "password": "password-baru-aman"}).status
			}
			e.store.Login(context.Background(), old)
			return 0
		})
		if n := e.count("SELECT COUNT(*) FROM sessions"); n != 1 {
			t.Fatalf("sesi tersisa %d: login dengan password lama lolos", n)
		}
		e.want(a.do("GET", "/api/me", nil), 401)
		e.want(e.anon().do("POST", "/api/auth/login", obj{"email": a.email, "password": password}), 401)
	})
}

func TestInjection(t *testing.T) {
	each(t, func(t *testing.T, e *env) {
		a := e.signup("ani")
		evil := []string{`' OR '1'='1`, `'; DROP TABLE users; --`, `" OR 1=1 --`, `\'; SELECT 1; --`, `$1 ? :x`, `<script>alert(1)</script>`}
		for _, v := range evil {
			id := store.NewID()
			e.want(a.do("POST", "/api/workspaces", obj{"id": id, "name": v}), 201)
			w, err := e.store.Workspace(context.Background(), a.id, id)
			if err != nil || w.Name != v || !slugOK.MatchString(w.Slug) {
				t.Fatalf("%q tersimpan sebagai %q (%q): %v", v, w.Name, w.Slug, err)
			}
			for _, r := range []response{
				e.anon().do("POST", "/api/auth/login", obj{"email": v, "password": v}),
				e.anon().do("POST", "/api/auth/login", obj{"email": a.email, "password": v}),
				(&client{e: e, cookie: strings.NewReplacer(";", "", `"`, "", " ", "").Replace(v)}).do("GET", "/api/me", nil),
			} {
				e.want(r, 401)
			}
			e.want(e.anon().do("POST", "/api/auth/check", obj{"token": v}), 410)
			e.want(e.anon().do("POST", "/api/invitations/preview", obj{"token": v}), 410)
			e.want(a.do("POST", "/api/workspaces", obj{"id": v, "name": "x"}), 400)
			e.want(a.do("POST", "/api/workspaces", obj{"id": store.NewID(), "name": "x", "slug": v}), 400)
		}
		e.want(a.do("GET", "/api/workspaces/'%20OR%20'1'='1", nil), 404)
		if e.count("SELECT COUNT(*) FROM users") != 1 {
			t.Fatal("tabel users berubah")
		}
		for _, v := range []string{"a@b.id\r\nBcc: c@d.id", "a@b.id\n", "Nama <a@b.id>", "a@b.id,c@d.id", "bukan-email"} {
			r := e.anon().do("POST", "/api/auth/email", obj{"email": "x" + v, "purpose": "signup"})
			if v == "a@b.id\n" { // spasi tepi dibuang, bukan diteruskan
				e.want(r, 202)
				continue
			}
			e.want(r, 400)
		}
		for _, v := range []string{"", "   ", "a\nb", "a\x00b", "a\u202eb", strings.Repeat("x", 81)} {
			e.want(a.do("POST", "/api/workspaces", obj{"id": store.NewID(), "name": v}), 400)
		}
	})
}

func TestAccessControl(t *testing.T) {
	each(t, func(t *testing.T, e *env) {
		admin, member, outsider := e.signup("admin"), e.signup("member"), e.signup("luar")
		ws, other := admin.workspace("satu"), outsider.workspace("dua")
		e.want(member.do("POST", "/api/invitations/accept", obj{"token": admin.link(ws, "member", 1)}), 200)
		admin.link(ws, "guest", 3)
		invs, _ := e.store.Invitations(context.Background(), ws)
		inv := invs[0].ID
		p := "/api/workspaces/" + ws
		calls := []struct {
			method, path string
			body         any
			member       int
		}{
			{"GET", p, nil, 200},
			{"PATCH", p + "/members/" + admin.id, obj{"role": "guest"}, 403},
			{"PATCH", p + "/members/" + member.id, obj{"role": "admin"}, 403},
			{"DELETE", p + "/members/" + admin.id, nil, 403},
			{"POST", p + "/invitations", obj{"role": "member", "max_uses": 1}, 403},
			{"POST", p + "/invitations", obj{"role": "admin", "email": "x@contoh.id"}, 403},
			{"DELETE", p + "/invitations/" + inv, nil, 403},
		}
		for _, c := range calls {
			e.want(e.anon().do(c.method, c.path, c.body), 401)
			e.want(outsider.do(c.method, c.path, c.body), 404)
			e.want(member.do(c.method, c.path, c.body), c.member)
		}
		// ID dari workspace lain tidak boleh diselipkan lewat workspace sendiri.
		e.want(outsider.do("DELETE", "/api/workspaces/"+other+"/invitations/"+inv, nil), 404)
		e.want(outsider.do("DELETE", "/api/workspaces/"+other+"/members/"+admin.id, nil), 404)
		if strings.Contains(member.do("GET", p, nil).body, "invitations") {
			t.Fatal("anggota biasa melihat undangan")
		}
		e.want(admin.do("DELETE", p+"/members/"+admin.id, nil), 409)
		// Tautan milik admin yang diturunkan ikut dicabut.
		e.want(admin.do("PATCH", p+"/members/"+member.id, obj{"role": "admin"}), 204)
		token := member.link(ws, "member", 5)
		e.want(admin.do("PATCH", p+"/members/"+member.id, obj{"role": "guest"}), 204)
		e.want(outsider.do("POST", "/api/invitations/accept", obj{"token": token}), 410)
		// Anggota yang dikeluarkan langsung kehilangan akses.
		e.want(admin.do("DELETE", p+"/members/"+member.id, nil), 204)
		e.want(member.do("GET", p, nil), 404)
	})
}

func TestEmailInvitation(t *testing.T) {
	each(t, func(t *testing.T, e *env) {
		admin, right, wrong := e.signup("admin"), e.signup("benar"), e.signup("salah")
		ws := admin.workspace("undang")
		r := e.want(admin.do("POST", "/api/workspaces/"+ws+"/invitations", obj{"role": "admin", "email": right.email}), 201)
		if strings.Contains(r.body, "url") {
			t.Fatal("token undangan email bocor ke pengundang")
		}
		token := e.lastToken(right.email)
		e.want(wrong.do("POST", "/api/invitations/accept", obj{"token": token}), 403)
		e.want(right.do("POST", "/api/invitations/accept", obj{"token": token}), 200)
		e.want(admin.do("POST", "/api/workspaces/"+ws+"/invitations", obj{"role": "admin", "max_uses": 1}), 400)
	})
}

func TestSessionsAndSecrets(t *testing.T) {
	each(t, func(t *testing.T, e *env) {
		a := e.signup("ani")
		second := e.anon()
		r := e.want(second.do("POST", "/api/auth/login", obj{"email": " ANI@contoh.id ", "password": password}), 200)
		for _, want := range []string{"__Host-", "HttpOnly", "Secure", "SameSite=Lax", "Path=/"} {
			if !strings.Contains(r.header.Get("Set-Cookie"), want) {
				t.Fatalf("cookie tanpa %s", want)
			}
		}
		first := second.cookie
		e.want(second.do("POST", "/api/auth/login", obj{"email": a.email, "password": password}), 200)
		if first == second.cookie {
			t.Fatal("token sesi tidak diganti")
		}
		e.want((&client{e: e, cookie: first}).do("GET", "/api/me", nil), 401)
		if strings.Contains(a.do("GET", "/api/me", nil).body, "argon2") {
			t.Fatal("hash password bocor")
		}
		token := e.emailToken(a.email, "magic")
		for _, q := range []string{"SELECT COUNT(*) FROM sessions WHERE token_hash = '" + second.cookie + "'",
			"SELECT COUNT(*) FROM auth_tokens WHERE token_hash = '" + token + "'",
			"SELECT COUNT(*) FROM jobs WHERE payload_json LIKE '%" + token + "%'",
			"SELECT COUNT(*) FROM users WHERE password_hash NOT LIKE '$argon2id$%'"} {
			if e.count(q) != 0 {
				t.Fatalf("rahasia tersimpan: %s", q)
			}
		}
		stale := second.cookie
		e.want(second.do("POST", "/api/auth/logout", nil), 200)
		e.want((&client{e: e, cookie: stale}).do("GET", "/api/me", nil), 401)
		// Token kedaluwarsa ditolak.
		if _, err := e.raw.Exec("UPDATE auth_tokens SET expires_at = 1"); err != nil {
			t.Fatal(err)
		}
		e.want(e.anon().do("POST", "/api/auth/complete", obj{"token": token}), 410)
	})
}

func TestNoAccountEnumeration(t *testing.T) {
	each(t, func(t *testing.T, e *env) {
		a := e.signup("ani")
		for _, p := range []string{"signup", "magic", "reset"} {
			x := e.anon().do("POST", "/api/auth/email", obj{"email": a.email, "purpose": p})
			y := e.anon().do("POST", "/api/auth/email", obj{"email": p + "-asing@contoh.id", "purpose": p})
			if x.status != y.status || x.body != y.body {
				t.Fatalf("%s membedakan: %v %v", p, x, y)
			}
		}
		x := e.anon().do("POST", "/api/auth/login", obj{"email": a.email, "password": "salah-salah-salah"})
		y := e.anon().do("POST", "/api/auth/login", obj{"email": "asing@contoh.id", "password": "salah-salah-salah"})
		if x.status != 401 || x.body != y.body {
			t.Fatalf("%v %v", x, y)
		}
	})
}

func TestRequestGuards(t *testing.T) {
	each(t, func(t *testing.T, e *env) {
		a := e.signup("ani")
		body := obj{"id": store.NewID(), "name": "x"}
		e.want(a.do("POST", "/api/workspaces", body, "Origin", "https://jahat.example"), 403)
		e.want(a.do("POST", "/api/workspaces", body, "Sec-Fetch-Site", "cross-site"), 403)
		e.want(a.do("POST", "/api/workspaces", obj{"id": store.NewID(), "name": "x"}, "Origin", "https://sprintline.test"), 201)
		e.want(a.do("POST", "/api/workspaces", body, "Content-Type", "text/plain"), 415)
		e.want(a.do("POST", "/api/workspaces", `{"id":"x","role":"admin"}`), 400)
		e.want(a.do("POST", "/api/workspaces", `{"name":"`+strings.Repeat("x", 140<<10)+`"}`), 413)
		e.want(a.do("GET", "/api/tidak-ada", nil), 404)
		r := e.want(e.anon().do("GET", "/w/apa-saja", nil), 200)
		for k, v := range map[string]string{"Content-Security-Policy": "script-src 'self';", "X-Content-Type-Options": "nosniff",
			"Referrer-Policy": "no-referrer", "Strict-Transport-Security": "max-age"} {
			if !strings.Contains(r.header.Get(k), v) {
				t.Fatalf("header %s: %q", k, r.header.Get(k))
			}
		}
		// Serentak pun, batas percobaan login per akun dari satu IP tidak terlewati.
		got := race(25, func(int) int {
			return e.anon().do("POST", "/api/auth/login", obj{"email": a.email, "password": "salah-salah-salah"}, "X-Forwarded-For", "9.9.9.9").status
		})
		if got[401] != 10 || got[429] != 15 {
			t.Fatal(got)
		}
	})
}

func TestClientIP(t *testing.T) {
	proxy := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}
	for _, c := range []struct{ remote, xff, want string }{
		{"203.0.113.9:1", "1.2.3.4", "203.0.113.9"}, // bukan proxy: header diabaikan
		{"10.0.0.1:1", "9.9.9.9, 1.2.3.4", "1.2.3.4"},
		{"10.0.0.1:1", "1.2.3.4, 10.0.0.2", "1.2.3.4"},
		{"10.0.0.1:1", "bukan-ip", "10.0.0.1"},
		{"[2001:db8:1:2:3::4]:1", "", "2001:db8:1:2::/64"},
	} {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = c.remote
		r.Header.Set("X-Forwarded-For", c.xff)
		if got := clientIP(r, proxy); got != c.want {
			t.Errorf("%+v: %s", c, got)
		}
	}
}
