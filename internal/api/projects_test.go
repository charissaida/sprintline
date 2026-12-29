package api

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"sprintline/internal/store"
)

func (c *client) project(ws, name, network string) string {
	c.e.t.Helper()
	id := store.NewID()
	c.e.want(c.do("POST", "/api/workspaces/"+ws+"/projects", obj{"id": id, "name": name, "network_type": network}), 201)
	return id
}

func (c *client) issue(p string, fields obj) store.IssueDetail {
	c.e.t.Helper()
	fields["id"] = store.NewID()
	return parse[store.IssueDetail](c.e, c.e.want(c.do("POST", "/api/projects/"+p+"/issues", fields), 201))
}

func (c *client) detail(p string) store.ProjectDetail {
	c.e.t.Helper()
	return parse[store.ProjectDetail](c.e, c.e.want(c.do("GET", "/api/projects/"+p, nil), 200))
}

func parse[T any](e *env, r response) (v T) {
	e.t.Helper()
	if err := json.Unmarshal([]byte(r.body), &v); err != nil {
		e.t.Fatal(err, r.body)
	}
	return v
}

func (c *client) join(admin *client, ws, role string) *client {
	c.e.t.Helper()
	c.e.want(c.do("POST", "/api/invitations/accept", obj{"token": admin.link(ws, role, 1)}), 200)
	return c
}

func TestRaceIssueNumbers(t *testing.T) {
	each(t, func(t *testing.T, e *env) {
		a := e.signup("ani")
		p := a.project(a.workspace("tim"), "Sprintline", "public")
		same := store.NewID()
		got := race(100, func(i int) int {
			id := store.NewID()
			if i < 5 {
				id = same // klik berulang tidak membuat tugas ganda
			}
			return a.do("POST", "/api/projects/"+p+"/issues", obj{"id": id, "title": fmt.Sprint("Tugas ", i)}).status
		})
		if got[201] != 100 || e.count("SELECT COUNT(*) FROM issues") != 96 || e.count("SELECT MAX(sequence_id) FROM issues") != 96 {
			t.Fatalf("%v, jumlah %d, nomor terbesar %d", got, e.count("SELECT COUNT(*) FROM issues"), e.count("SELECT MAX(sequence_id) FROM issues"))
		}
		if e.count("SELECT COUNT(DISTINCT sort_order) FROM issues") != 96 {
			t.Fatal("urutan ganda")
		}
	})
}

func TestRaceEditSameVersion(t *testing.T) {
	each(t, func(t *testing.T, e *env) {
		a := e.signup("ani")
		p := a.project(a.workspace("tim"), "Sprintline", "public")
		v := a.issue(p, obj{"title": "Awal"})
		got := race(10, func(i int) int {
			return a.do("PATCH", "/api/projects/"+p+"/issues/"+v.ID, obj{"version": v.Version, "title": fmt.Sprint("Versi ", i)}).status
		})
		if got[200] != 1 || got[409] != 9 {
			t.Fatal(got)
		}
	})
}

func TestRaceMove(t *testing.T) {
	each(t, func(t *testing.T, e *env) {
		a := e.signup("ani")
		p := a.project(a.workspace("tim"), "Sprintline", "public")
		states := a.detail(p).States
		var ids []string
		for i := range 8 {
			ids = append(ids, a.issue(p, obj{"title": fmt.Sprint(i), "state_id": states[0].ID}).ID)
		}
		got := race(40, func(i int) int {
			return a.do("POST", "/api/projects/"+p+"/issues/"+ids[i%8]+"/move", obj{"state_id": states[1].ID, "before_id": ids[(i*3+1)%8]}).status
		})
		if got[200] != 40 || e.count("SELECT COUNT(DISTINCT sort_order) FROM issues WHERE state_id = '"+states[1].ID+"'") != 8 {
			t.Fatal(got)
		}
		// Menyisipkan terus di celah yang sama akhirnya menghabiskan ruang desimal dan memicu penomoran ulang.
		for i := range 60 {
			e.want(a.do("POST", "/api/projects/"+p+"/issues/"+ids[1+i%2]+"/move", obj{"state_id": states[2].ID, "before_id": ids[0]}), 200)
			if i == 0 {
				e.want(a.do("POST", "/api/projects/"+p+"/issues/"+ids[0]+"/move", obj{"state_id": states[2].ID}), 200)
			}
		}
		if e.count("SELECT COUNT(DISTINCT sort_order) FROM issues WHERE state_id = '"+states[2].ID+"'") != 3 {
			t.Fatal("urutan ganda setelah penyisipan berulang")
		}
		list := parse[struct{ Issues []store.Issue }](e, a.do("GET", "/api/projects/"+p+"/issues", nil)).Issues
		order := map[string]float64{}
		for _, v := range list {
			order[v.ID] = v.SortOrder
		}
		if !(order[ids[1]] < order[ids[2]] && order[ids[2]] < order[ids[0]]) {
			t.Fatalf("urutan salah: %v", order)
		}
	})
}

func TestRaceParentCycle(t *testing.T) {
	each(t, func(t *testing.T, e *env) {
		a := e.signup("ani")
		p := a.project(a.workspace("tim"), "Sprintline", "public")
		for range 8 {
			x, y := a.issue(p, obj{"title": "x"}), a.issue(p, obj{"title": "y"})
			got := race(2, func(i int) int {
				pair := [][2]string{{x.ID, y.ID}, {y.ID, x.ID}}[i]
				return a.do("PATCH", "/api/projects/"+p+"/issues/"+pair[0], obj{"version": 1, "parent_id": pair[1]}).status
			})
			if got[200] != 1 || got[400] != 1 {
				t.Fatal(got)
			}
		}
	})
}

func TestProjectAccess(t *testing.T) {
	each(t, func(t *testing.T, e *env) {
		admin, member, guest, outsider := e.signup("admin"), e.signup("member"), e.signup("tamu"), e.signup("luar")
		ws := admin.workspace("satu")
		member.join(admin, ws, "member")
		guest.join(admin, ws, "guest")
		foreign := outsider.project(outsider.workspace("dua"), "Asing", "public")
		foreignState, foreignIssue := outsider.detail(foreign).States[0].ID, outsider.issue(foreign, obj{"title": "asing"})
		outsider.do("POST", "/api/projects/"+foreign+"/labels", obj{"name": "asing", "color": "#112233"})
		foreignLabel := outsider.detail(foreign).Labels[0].ID

		private, public := admin.project(ws, "Rahasia", "private"), admin.project(ws, "Terbuka", "public")
		hidden := admin.issue(private, obj{"title": "rahasia"})
		state := admin.detail(private).States[0].ID
		admin.do("POST", "/api/projects/"+private+"/labels", obj{"name": "x", "color": "#112233"})
		label := admin.detail(private).Labels[0].ID
		p := "/api/projects/" + private
		calls := []struct {
			method, path string
			body         any
		}{
			{"GET", p, nil}, {"PATCH", p, obj{"name": "x", "identifier": "X", "description": "", "network_type": "public"}}, {"DELETE", p, nil},
			{"PUT", p + "/members/" + member.id, obj{"role": "admin"}}, {"DELETE", p + "/members/" + admin.id, nil},
			{"POST", p + "/states", obj{"name": "x", "color": "#112233", "group": "started"}}, {"PUT", p + "/states/order", obj{"ids": []string{state}}},
			{"PATCH", p + "/states/" + state, obj{"name": "x", "color": "#112233", "group": "started"}}, {"DELETE", p + "/states/" + state, nil},
			{"POST", p + "/labels", obj{"name": "y", "color": "#112233"}}, {"PATCH", p + "/labels/" + label, obj{"name": "y", "color": "#112233"}}, {"DELETE", p + "/labels/" + label, nil},
			{"GET", p + "/issues", nil}, {"GET", p + "/issues/1", nil}, {"POST", p + "/issues", obj{"id": store.NewID(), "title": "x"}},
			{"PATCH", p + "/issues/" + hidden.ID, obj{"version": 1, "title": "x"}}, {"POST", p + "/issues/" + hidden.ID + "/move", obj{"state_id": state}},
			{"DELETE", p + "/issues/" + hidden.ID, nil}, {"GET", p + "/events", nil},
		}
		for _, c := range calls {
			e.want(e.anon().do(c.method, c.path, c.body), 401)
			for _, who := range []*client{outsider, member, guest} {
				e.want(who.do(c.method, c.path, c.body), 404)
			}
		}
		e.want(outsider.do("GET", "/api/workspaces/"+ws+"/projects", nil), 404)
		e.want(outsider.do("POST", "/api/workspaces/"+ws+"/projects", obj{"id": store.NewID(), "name": "x", "network_type": "public"}), 404)
		e.want(outsider.do("PATCH", "/api/workspaces/"+ws, obj{"name": "x", "slug": "xxx"}), 404)
		e.want(member.do("PATCH", "/api/workspaces/"+ws, obj{"name": "x", "slug": "xxx"}), 403)
		e.want(guest.do("POST", "/api/workspaces/"+ws+"/projects", obj{"id": store.NewID(), "name": "x", "network_type": "public"}), 403)
		if r := member.do("GET", "/api/workspaces/"+ws+"/projects", nil); strings.Contains(r.body, "Rahasia") || !strings.Contains(r.body, "Terbuka") {
			t.Fatal(r.body)
		}
		if r := guest.do("GET", "/api/workspaces/"+ws+"/projects", nil); r.body != "[]\n" {
			t.Fatal(r.body)
		}

		// Tamu proyek hanya dapat membaca. Anggota tidak dapat mengubah pengaturan.
		e.want(admin.do("PUT", p+"/members/"+guest.id, obj{"role": "guest"}), 204)
		e.want(admin.do("PUT", p+"/members/"+guest.id, obj{"role": "admin"}), 400)
		e.want(admin.do("PUT", p+"/members/"+outsider.id, obj{"role": "member"}), 404)
		q := "/api/projects/" + public
		mine := member.issue(public, obj{"title": "milik anggota"})
		theirs := admin.issue(public, obj{"title": "milik admin"})
		for _, c := range calls {
			read := c.method == "GET"
			if strings.HasSuffix(c.path, "/events") {
				continue
			}
			want := 403
			if read {
				want = 200
			}
			e.want(guest.do(c.method, c.path, c.body), want)
		}
		e.want(member.do("DELETE", q+"/issues/"+theirs.ID, nil), 403)
		e.want(member.do("DELETE", q+"/issues/"+mine.ID, nil), 204)
		e.want(member.do("DELETE", q, nil), 403)
		e.want(member.do("POST", q+"/states", obj{"name": "x", "color": "#112233", "group": "started"}), 403)

		// ID dari proyek lain ditolak di setiap kolom.
		for _, f := range []obj{{"state_id": foreignState}, {"labels": []string{foreignLabel}}, {"assignees": []string{outsider.id}},
			{"parent_id": foreignIssue.ID}, {"parent_id": hidden.ID}, {"state_id": state}, {"labels": []string{label}}, {"assignees": []string{guest.id}}} {
			f["version"] = 1
			e.want(admin.do("PATCH", q+"/issues/"+theirs.ID, f), 400)
			delete(f, "version")
			f["id"], f["title"] = store.NewID(), "x"
			e.want(admin.do("POST", q+"/issues", f), 400)
		}
		e.want(admin.do("PATCH", q+"/issues/"+hidden.ID, obj{"version": 1, "title": "x"}), 404)
		e.want(admin.do("POST", q+"/issues/"+hidden.ID+"/move", obj{"state_id": admin.detail(public).States[0].ID}), 404)
		e.want(admin.do("DELETE", q+"/labels/"+label, nil), 404)
		e.want(outsider.do("POST", "/api/projects/"+foreign+"/issues", obj{"id": theirs.ID, "title": "x"}), 409)

		// Dikeluarkan lalu diundang lagi: akses ke proyek privat tidak boleh kembali.
		e.want(admin.do("PUT", p+"/members/"+member.id, obj{"role": "member"}), 204)
		e.want(admin.do("PATCH", q+"/issues/"+theirs.ID, obj{"version": 1, "assignees": []string{member.id}}), 200)
		e.want(admin.do("DELETE", "/api/workspaces/"+ws+"/members/"+member.id, nil), 204)
		member.join(admin, ws, "member")
		e.want(member.do("GET", p, nil), 404)
		if e.count("SELECT COUNT(*) FROM issue_assignees") != 0 {
			t.Fatal("penugasan lama tersisa")
		}
		e.want(admin.do("DELETE", p, nil), 204)
		if e.count("SELECT COUNT(*) FROM issues WHERE project_id = '"+private+"'") != 0 {
			t.Fatal("tugas tersisa setelah proyek dihapus")
		}
	})
}

func TestIssueFields(t *testing.T) {
	each(t, func(t *testing.T, e *env) {
		a := e.signup("ani")
		ws := a.workspace("tim")
		p := a.project(ws, "Sprint Line", "public")
		if d := a.detail(p); d.Project.Identifier != "SL" || len(d.States) != 6 {
			t.Fatalf("%+v", d)
		}
		if id := a.project(ws, "Super Lama", "public"); a.detail(id).Project.Identifier != "SL2" {
			t.Fatal("kode ganda")
		}
		q := "/api/projects/" + p
		v := a.issue(p, obj{"title": "  Rapikan \n judul ", "description": "<script>alert(1)</script>'; DROP TABLE issues; --", "priority": "high",
			"estimate": 3, "start_date": "2026-01-01", "due_date": "2026-01-31", "assignees": []string{a.id, a.id}})
		if v.Title != "Rapikan judul" || *v.Estimate != 3 || len(v.Assignees) != 1 || strings.Contains(v.Description, "script") || !strings.Contains(v.Description, "DROP TABLE") || v.Number != 1 {
			t.Fatalf("%+v", v)
		}
		r := parse[store.IssueDetail](e, e.want(a.do("PATCH", q+"/issues/"+v.ID, obj{"version": 1, "due_date": nil, "estimate": nil, "assignees": []string{}}), 200))
		if r.DueDate != nil || r.Estimate != nil || len(r.Assignees) != 0 || *r.StartDate != "2026-01-01" || r.Priority != "high" || r.Version != 2 {
			t.Fatalf("%+v", r)
		}
		for _, f := range []obj{{"title": ""}, {"title": nil}, {"title": strings.Repeat("x", 251)}, {"priority": "x"}, {"estimate": -1}, {"estimate": 1.5},
			{"due_date": "2026-02-30"}, {"due_date": "2025-12-31"}, {"state_id": nil}, {"parent_id": v.ID}, {"description": "a\x00b"}, {"asing": 1}} {
			f["version"] = 2
			e.want(a.do("PATCH", q+"/issues/"+v.ID, f), 400)
		}
		e.want(a.do("GET", q+"/issues/%00", nil), 404)
		e.want(a.do("GET", "/api/projects/%00", nil), 404)
		e.want(a.do("GET", q+"/issues?after=x'%20OR%201=1", nil), 404)

		states := a.detail(p).States
		e.want(a.do("DELETE", q+"/states/"+v.StateID, nil), 400) // masih dipakai
		e.want(a.do("DELETE", q+"/states/"+states[5].ID, nil), 204)
		e.want(a.do("PUT", q+"/states/order", obj{"ids": []string{states[0].ID}}), 409)
		ids := []string{states[4].ID, states[3].ID, states[2].ID, states[1].ID, states[0].ID}
		e.want(a.do("PUT", q+"/states/order", obj{"ids": ids}), 204)
		if a.detail(p).States[0].ID != ids[0] {
			t.Fatal("urutan status tidak tersimpan")
		}
		e.want(a.do("POST", q+"/states", obj{"name": "x", "color": "red;}", "group": "started"}), 400)
		e.want(a.do("PATCH", q, obj{"name": "x", "identifier": "SL2", "description": "", "network_type": "public"}), 400)
		e.want(a.do("PATCH", q, obj{"name": "x", "identifier": "a-b", "description": "", "network_type": "public"}), 400)
		e.want(a.do("PATCH", "/api/workspaces/"+ws, obj{"name": "Baru", "slug": "baru"}), 204)
		b := e.signup("budi")
		b.workspace("lain")
		e.want(a.do("PATCH", "/api/workspaces/"+ws, obj{"name": "Baru", "slug": "lain"}), 400)
	})
}

func TestIssuePaging(t *testing.T) {
	each(t, func(t *testing.T, e *env) {
		a := e.signup("ani")
		p := a.project(a.workspace("tim"), "Sprintline", "public")
		state := a.detail(p).States[0].ID
		var q []string
		for i := range 1200 {
			q = append(q, fmt.Sprintf("('%s','%s',%d,'T','%s','none',%d,0,0)", store.NewID(), p, i+1, state, i))
		}
		if _, err := e.raw.Exec("INSERT INTO issues (id, project_id, sequence_id, title, state_id, priority, sort_order, created_at, updated_at) VALUES " + strings.Join(q, ",")); err != nil {
			t.Fatal(err)
		}
		seen, after := map[int]bool{}, 0
		for pages := 1; ; pages++ {
			r := parse[struct {
				Issues []store.Issue
				More   bool
			}](e, e.want(a.do("GET", fmt.Sprintf("/api/projects/%s/issues?after=%d", p, after), nil), 200))
			for _, v := range r.Issues {
				seen[v.Number], after = true, v.Number
			}
			if !r.More {
				if pages != 3 || len(seen) != 1200 {
					t.Fatal(pages, len(seen))
				}
				return
			}
		}
	})
}

func (c *client) listen(p string) (<-chan string, func()) {
	c.e.t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	req, _ := http.NewRequestWithContext(ctx, "GET", c.e.srv.URL+"/api/projects/"+p+"/events", nil)
	req.Header.Set("Cookie", cookieName+"="+c.cookie)
	res, err := http.DefaultClient.Do(req)
	if err != nil || res.StatusCode != 200 {
		c.e.t.Fatal(err, res)
	}
	out := make(chan string, 100)
	go func() {
		defer close(out)
		defer res.Body.Close()
		sc := bufio.NewScanner(res.Body)
		event := ""
		for sc.Scan() {
			if v, ok := strings.CutPrefix(sc.Text(), "event: "); ok {
				event = v
			} else if v, ok := strings.CutPrefix(sc.Text(), "data: "); ok {
				out <- event + " " + v
			}
		}
	}()
	c.e.t.Cleanup(cancel)
	return out, cancel
}

func next(t *testing.T, ch <-chan string) string {
	t.Helper()
	select {
	case v, ok := <-ch:
		if !ok {
			return "putus"
		}
		return v
	case <-time.After(5 * time.Second):
		t.Fatal("tidak ada kejadian")
		return ""
	}
}

func TestLiveEvents(t *testing.T) {
	each(t, func(t *testing.T, e *env) {
		a, b := e.signup("ani"), e.signup("budi")
		ws := a.workspace("tim")
		b.join(a, ws, "member")
		p, other := a.project(ws, "Satu", "public"), a.project(ws, "Dua", "public")
		open := func(c *client) <-chan string {
			ch, _ := c.listen(p)
			if v := next(t, ch); !strings.HasPrefix(v, "ready") {
				t.Fatal(v)
			}
			return ch
		}
		ch := open(b)
		a.issue(other, obj{"title": "proyek lain"})
		v := a.issue(p, obj{"title": "baris\nbaru"})
		if got := next(t, ch); !strings.HasPrefix(got, "issue ") || !strings.Contains(got, v.ID) {
			t.Fatal(got)
		}
		a.do("DELETE", "/api/projects/"+p+"/issues/"+v.ID, nil)
		if got := next(t, ch); !strings.HasPrefix(got, "deleted ") {
			t.Fatal(got)
		}
		// Koneksi diputus segera saat akses atau sesi berakhir.
		e.want(a.do("PATCH", "/api/projects/"+p, obj{"name": "Satu", "identifier": "SAT", "description": "", "network_type": "private"}), 204)
		for got := next(t, ch); got != "putus"; got = next(t, ch) {
			if !strings.HasPrefix(got, "project") {
				t.Fatal(got)
			}
		}
		ch = open(a)
		e.want(a.do("POST", "/api/auth/logout", nil), 200)
		if got := next(t, ch); got != "putus" {
			t.Fatal(got)
		}
	})
}

func TestCopyDatabase(t *testing.T) {
	each(t, func(t *testing.T, dst *env) {
		ctx := context.Background()
		src := newEnv(t, "sqlite", filepath.Join(t.TempDir(), "sumber.db"))
		a := src.signup("ani")
		p := a.project(a.workspace("tim"), "Sprintline", "public")
		child := a.issue(p, obj{"title": "anak é '", "assignees": []string{a.id}, "estimate": 2, "due_date": "2026-02-01"})
		parent := a.issue(p, obj{"title": "induk"})
		src.want(a.do("PATCH", "/api/projects/"+p+"/issues/"+child.ID, obj{"version": 1, "parent_id": parent.ID}), 200)
		copied := map[string]bool{"goose_db_version": true, "sqlite_sequence": true}
		if err := src.store.CopyTo(ctx, dst.store, func(name string, _ int) { copied[name] = true }); err != nil {
			t.Fatal(err)
		}
		rows, err := src.raw.Query("SELECT name FROM sqlite_master WHERE type = 'table'")
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		for rows.Next() {
			var name string
			rows.Scan(&name)
			if !copied[name] {
				t.Errorf("tabel %s belum ikut disalin", name)
			}
		}
		// Sesi, password, dan data tetap berfungsi di database baru, dan nomor berlanjut.
		moved := &client{e: dst, cookie: a.cookie, id: a.id}
		got := parse[store.IssueDetail](dst, dst.want(moved.do("GET", "/api/projects/"+p+"/issues/1", nil), 200))
		if got.Title != child.Title || *got.ParentID != parent.ID || *got.Estimate != 2 || len(got.Assignees) != 1 || got.SortOrder != child.SortOrder {
			t.Fatalf("%+v", got)
		}
		if moved.issue(p, obj{"title": "baru"}).Number != 3 {
			t.Fatal("nomor tidak berlanjut")
		}
		dst.want(dst.anon().do("POST", "/api/auth/login", obj{"email": a.email, "password": password}), 200)
		if err := src.store.CopyTo(ctx, dst.store, func(string, int) {}); err == nil {
			t.Fatal("menimpa database yang sudah berisi")
		}
	})
}

// Kedua berkas migrasi harus menghasilkan kolom yang sama.
func TestMigrationsMatch(t *testing.T) {
	for _, name := range []string{"00001_init.sql", "00002_projects.sql", "00003_timeline.sql", "00004_cycles.sql", "00005_notifications.sql", "00006_pages.sql"} {
		a, err := os.ReadFile("../../migrations/sqlite/" + name)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := os.ReadFile("../../migrations/postgres/" + name)
		if string(a) != strings.ReplaceAll(string(b), "chr(", "char(") { // satu-satunya beda nama fungsi
			t.Errorf("%s berbeda", name)
		}
	}
}
