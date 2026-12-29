package api

import (
	"context"
	"os"
	"strings"
	"testing"

	"sprintline/internal/store"
)

func (c *client) page(p, access string) store.Page {
	c.e.t.Helper()
	return parse[store.Page](c.e, c.e.want(c.do("POST", "/api/projects/"+p+"/pages", obj{"id": store.NewID(), "name": "Panduan", "access": access}), 201))
}

func TestPageAccess(t *testing.T) {
	each(t, func(t *testing.T, e *env) {
		admin, member, guest, outsider := e.signup("admin"), e.signup("member"), e.signup("tamu"), e.signup("luar")
		ws := admin.workspace("tim")
		member.join(admin, ws, "member")
		guest.join(admin, ws, "guest")
		p := admin.project(ws, "Satu", "public")
		theirs := outsider.project(outsider.workspace("dua"), "Dua", "public")
		base := "/api/projects/" + p + "/pages"
		e.want(admin.do("PUT", "/api/projects/"+p+"/members/"+guest.id, obj{"role": "guest"}), 204)
		shared, secret := member.page(p, "public"), member.page(p, "private")
		edit := func(v store.Page, f obj) obj { f["version"] = v.Version; return f }

		for _, c := range []struct {
			method, path string
			body         any
		}{{"GET", base, nil}, {"POST", base, obj{"id": store.NewID(), "name": "x", "access": "public"}}, {"GET", base + "/" + shared.ID, nil},
			{"PATCH", base + "/" + shared.ID, obj{"version": 1, "name": "x"}}, {"DELETE", base + "/" + shared.ID, nil}} {
			e.want(e.anon().do(c.method, c.path, c.body), 401)
			e.want(outsider.do(c.method, c.path, c.body), 404)
			if strings.Contains(c.path, shared.ID) {
				e.want(outsider.do(c.method, strings.Replace(c.path, p, theirs, 1), c.body), 404)
			}
			want := 403
			if c.method == "GET" {
				want = 200
			}
			e.want(guest.do(c.method, c.path, c.body), want)
		}
		// Halaman pribadi tidak terlihat siapa pun selain pembuatnya, termasuk admin.
		for _, who := range []*client{admin, guest} {
			if r := e.want(who.do("GET", base, nil), 200); strings.Contains(r.body, secret.ID) || !strings.Contains(r.body, shared.ID) {
				t.Fatal(r.body)
			}
			e.want(who.do("GET", base+"/"+secret.ID, nil), 404)
		}
		e.want(admin.do("PATCH", base+"/"+secret.ID, obj{"version": 1, "name": "x"}), 404)
		e.want(admin.do("DELETE", base+"/"+secret.ID, nil), 404)
		e.want(admin.do("POST", base, obj{"id": secret.ID, "name": "x", "access": "public"}), 409)
		e.want(outsider.do("POST", "/api/projects/"+theirs+"/pages", obj{"id": shared.ID, "name": "x", "access": "public"}), 409)

		// Admin boleh mengunci, tetapi tidak dapat menyembunyikan halaman orang lain.
		e.want(admin.do("PATCH", base+"/"+shared.ID, edit(shared, obj{"access": "private"})), 403)
		shared = parse[store.Page](e, e.want(admin.do("PATCH", base+"/"+shared.ID, edit(shared, obj{"locked": true})), 200))
		e.want(member.do("PATCH", base+"/"+shared.ID, edit(shared, obj{"body": "<p>x</p>"})), 400)
		e.want(admin.do("PATCH", base+"/"+shared.ID, edit(shared, obj{"name": "x", "locked": false})), 400)
		other := e.signup("lain")
		other.join(admin, ws, "member")
		e.want(other.do("PATCH", base+"/"+shared.ID, edit(shared, obj{"locked": false})), 403)
		e.want(other.do("DELETE", base+"/"+shared.ID, nil), 403)
		shared = parse[store.Page](e, e.want(member.do("PATCH", base+"/"+shared.ID, edit(shared, obj{"locked": false})), 200))
		shared = parse[store.Page](e, e.want(other.do("PATCH", base+"/"+shared.ID, edit(shared, obj{"body": "<p>x</p>"})), 200))
		for _, f := range []obj{{"name": ""}, {"name": nil}, {"body": nil}, {"access": "x"}, {"access": nil}, {"locked": nil}, {"body": strings.Repeat("a", 50001)}, {"created_by": "x"}} {
			e.want(member.do("PATCH", base+"/"+shared.ID, edit(shared, f)), 400)
		}

		// Tabel dipertahankan, gaya dan kejadian dibuang.
		table := `<h2>a</h2><table><tbody><tr><th colspan="2" rowspan="1"><p>b</p></th></tr><tr><td colspan="1" rowspan="1"><p>c</p></td></tr></tbody></table>`
		dirty := strings.NewReplacer("<table>", `<table style="position:fixed" onclick="x()"><colgroup><col style="width:9px"></colgroup>`, `colspan="1"`, `colspan="1" onmouseover="x()"`).Replace(table) + `<script>x()</script>`
		if v := parse[store.Page](e, e.want(member.do("PATCH", base+"/"+shared.ID, edit(shared, obj{"body": dirty})), 200)); v.Body != table {
			t.Fatal(v.Body)
		}
		// Perubahan serentak dari versi yang sama: tepat satu yang menang.
		if got := race(10, func(int) int {
			return member.do("PATCH", base+"/"+secret.ID, obj{"version": 1, "body": "<p>x</p>"}).status
		}); got[200] != 1 || got[409] != 9 {
			t.Fatal(got)
		}
		e.want(admin.do("DELETE", base+"/"+shared.ID, nil), 204)
		e.want(member.do("DELETE", base+"/"+secret.ID, nil), 204)
	})
}

func TestPageMentions(t *testing.T) {
	each(t, func(t *testing.T, e *env) {
		a, b := e.signup("ani"), e.signup("budi")
		ws := a.workspace("tim")
		b.join(a, ws, "member")
		p := a.project(ws, "Sprintline", "public")
		v := a.page(p, "private")
		q := "/api/projects/" + p + "/pages/" + v.ID
		patch := func(f obj) {
			t.Helper()
			f["version"] = v.Version
			v = parse[store.Page](e, e.want(a.do("PATCH", q, f), 200))
		}
		patch(obj{"body": "<p>" + tag(b) + "</p>"})
		if b.kinds() != "" {
			t.Fatal("halaman pribadi terungkap lewat notifikasi")
		}
		patch(obj{"access": "public"})
		if n := b.notes(); len(n) != 1 || n[0].PageID != v.ID || n[0].IssueID != "" || n[0].Title != "Panduan" {
			t.Fatalf("%+v", n)
		}
		patch(obj{"body": "<p>lagi " + tag(b) + "</p>"})
		if b.kinds() != "mention" {
			t.Fatal(b.kinds())
		}
		e.age()
		e.due()
		if last := e.mail.sent[len(e.mail.sent)-1]; !strings.Contains(last.body, "ani menyebut Anda di halaman SPR\nPanduan\nhttps://sprintline.test/w/tim/SPR/pages/"+v.ID) {
			t.Fatalf("%+v", last)
		}
		patch(obj{"access": "private"})
		if len(b.notes()) != 0 {
			t.Fatal("nama halaman pribadi bocor")
		}
		patch(obj{"access": "public"})
		e.want(b.do("POST", "/api/notifications/read", obj{"page_id": v.ID}), 204)
		if b.kinds() != "" {
			t.Fatal(b.kinds())
		}
		e.want(a.do("DELETE", q, nil), 204)
		if e.count("SELECT COUNT(*) FROM notifications") != 0 {
			t.Fatal("notifikasi tertinggal")
		}
	})
}

func TestViews(t *testing.T) {
	each(t, func(t *testing.T, e *env) {
		admin, member, guest, outsider := e.signup("admin"), e.signup("member"), e.signup("tamu"), e.signup("luar")
		ws := admin.workspace("tim")
		member.join(admin, ws, "member")
		guest.join(admin, ws, "guest")
		p := admin.project(ws, "Satu", "public")
		theirs := outsider.project(outsider.workspace("dua"), "Dua", "public")
		base := "/api/projects/" + p + "/views"
		e.want(admin.do("PUT", "/api/projects/"+p+"/members/"+guest.id, obj{"role": "guest"}), 204)
		view := func(access string, filters obj) obj {
			return obj{"name": "Tugas saya", "layout": "board", "access": access, "filters": filters}
		}
		save := func(c *client, access string) string {
			t.Helper()
			return parse[store.View](e, e.want(c.do("POST", base, view(access, obj{"assignee": []string{"me"}, "group": "priority"})), 200)).ID
		}
		shared, secret, own := save(member, "public"), save(member, "private"), save(guest, "private")
		seen := func(c *client) (n int) { return len(c.detail(p).Views) }
		if seen(member) != 2 || seen(admin) != 1 || seen(guest) != 2 {
			t.Fatal(seen(member), seen(admin), seen(guest))
		}
		for _, v := range member.detail(p).Views {
			if string(v.Filters) != `{"assignee":["me"],"group":"priority"}` || v.Layout != "board" {
				t.Fatalf("%+v", v)
			}
		}
		e.want(e.anon().do("POST", base, view("private", obj{})), 401)
		e.want(outsider.do("POST", base, view("private", obj{})), 404)
		e.want(guest.do("POST", base, view("public", obj{})), 403)
		for _, m := range []string{"PATCH", "DELETE"} {
			e.want(outsider.do(m, base+"/"+shared, view("public", obj{})), 404)
			e.want(outsider.do(m, strings.Replace(base, p, theirs, 1)+"/"+shared, view("public", obj{})), 404)
			e.want(guest.do(m, base+"/"+shared, view("private", obj{})), 403)
			e.want(admin.do(m, base+"/"+secret, view("public", obj{})), 404)
		}
		// Admin boleh memperbaiki tampilan bersama tanpa mengubah pemilik dan siapa yang melihatnya.
		e.want(admin.do("PATCH", base+"/"+shared, view("private", obj{"due": []string{"late"}})), 200)
		if seen(admin) != 1 {
			t.Fatal("tampilan bersama hilang")
		}
		for _, f := range []obj{{"x": 1}, {"state": "x"}, {"state": []string{"'; DROP TABLE issues; --"}}, {"group": "x"}, {"sort": "id; --"}, {"query": strings.Repeat("a", 101)}, {"label": make([]string, 51)}} {
			e.want(member.do("POST", base, view("private", f)), 400)
		}
		for _, l := range []string{"calendar", "gantt"} {
			v := view("private", obj{})
			v["layout"] = l
			id := parse[store.View](e, e.want(member.do("POST", base, v), 200)).ID
			e.want(member.do("DELETE", base+"/"+id, nil), 204)
		}
		bad := view("private", obj{})
		bad["layout"] = "x"
		e.want(member.do("POST", base, bad), 400)
		e.want(guest.do("DELETE", base+"/"+own, nil), 204)
		// Batas jumlah tetap berlaku saat disimpan serentak.
		if got := race(55, func(int) int { return guest.do("POST", base, view("private", obj{})).status }); got[200] != 50 || got[400] != 5 {
			t.Fatal(got)
		}
	})
}

// Notifikasi lama selamat saat tabelnya disalin, juga saat migrasinya dibatalkan.
func TestNotificationMigration(t *testing.T) {
	each(t, func(t *testing.T, e *env) {
		a, b := e.signup("ani"), e.signup("budi")
		ws := a.workspace("tim")
		b.join(a, ws, "member")
		p := a.project(ws, "Sprintline", "public")
		v := a.issue(p, obj{"title": "x", "assignees": []string{b.id}})
		a.comment("/api/projects/"+p+"/issues/"+v.ID, "<p>y</p>")
		raw, err := os.ReadFile("../../migrations/sqlite/00006_pages.sql")
		if err != nil {
			t.Fatal(err)
		}
		up, down, _ := strings.Cut(string(raw), "-- +goose Down")
		for _, sql := range []string{down, up} {
			if _, err := e.raw.ExecContext(context.Background(), sql); err != nil {
				t.Fatal(err)
			}
		}
		if b.kinds() != "comment,assigned" {
			t.Fatal(b.kinds())
		}
		if a.page(p, "public").ID == "" {
			t.Fatal("tabel halaman tidak kembali")
		}
	})
}
