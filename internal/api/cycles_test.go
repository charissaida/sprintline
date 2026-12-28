package api

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"sprintline/internal/store"
)

func (c *client) cycle(p, name string) string {
	c.e.t.Helper()
	c.e.want(c.do("POST", "/api/projects/"+p+"/cycles", obj{"name": name, "start_date": "2026-01-05", "end_date": "2026-01-18"}), 204)
	for _, v := range c.detail(p).Cycles {
		if v.Name == name {
			return v.ID
		}
	}
	c.e.t.Fatal("sprint tidak ditemukan")
	return ""
}

func (c *client) module(p, name string, fields obj) string {
	c.e.t.Helper()
	fields["name"] = name
	c.e.want(c.do("POST", "/api/projects/"+p+"/modules", fields), 204)
	for _, v := range c.detail(p).Modules {
		if v.Name == name {
			return v.ID
		}
	}
	c.e.t.Fatal("modul tidak ditemukan")
	return ""
}

func TestCycleAccess(t *testing.T) {
	each(t, func(t *testing.T, e *env) {
		admin, member, guest, outsider := e.signup("admin"), e.signup("member"), e.signup("tamu"), e.signup("luar")
		ws := admin.workspace("tim")
		member.join(admin, ws, "member")
		guest.join(admin, ws, "guest")
		p := admin.project(ws, "Satu", "public")
		base := "/api/projects/" + p
		e.want(admin.do("PUT", base+"/members/"+guest.id, obj{"role": "guest"}), 204)
		cycle, module := member.cycle(p, "Sprint 1"), member.module(p, "Kasir", obj{"lead_id": member.id, "members": []string{admin.id, admin.id, member.id}})
		body, dates := obj{"name": "x"}, obj{"name": "x", "start_date": "2026-01-05", "end_date": "2026-01-18"}
		calls := []struct {
			method, path string
			body         any
		}{
			{"POST", base + "/cycles", dates}, {"PATCH", base + "/cycles/" + cycle, dates}, {"DELETE", base + "/cycles/" + cycle, nil},
			{"POST", base + "/modules", body}, {"PATCH", base + "/modules/" + module, body}, {"DELETE", base + "/modules/" + module, nil},
		}
		theirs := outsider.project(outsider.workspace("dua"), "Dua", "public")
		for _, c := range calls {
			e.want(e.anon().do(c.method, c.path, c.body), 401)
			e.want(outsider.do(c.method, c.path, c.body), 404)
			e.want(guest.do(c.method, c.path, c.body), 403)
			if c.method != "POST" { // sprint proyek lain tidak dapat disentuh lewat proyek sendiri
				e.want(outsider.do(c.method, strings.Replace(c.path, p, theirs, 1), c.body), 404)
			}
		}
		// ID dari proyek lain ditolak.
		far, farModule := outsider.cycle(theirs, "Asing"), outsider.module(theirs, "Asing", obj{})
		v := admin.issue(p, obj{"title": "x"})
		for _, f := range []obj{{"cycle_id": far}, {"module_id": farModule}, {"cycle_id": module}} {
			f["version"] = 1
			e.want(admin.do("PATCH", base+"/issues/"+v.ID, f), 400)
			delete(f, "version")
			f["id"], f["title"] = store.NewID(), "x"
			e.want(admin.do("POST", base+"/issues", f), 400)
		}
		for _, f := range []obj{{"lead_id": outsider.id}, {"members": []string{outsider.id}}, {"target_date": "2026-02-30"}, {"name": ""}} {
			if f["name"] == nil {
				f["name"] = "x"
			}
			e.want(admin.do("PATCH", base+"/modules/"+module, f), 400)
		}
		for _, d := range [][2]string{{"2026-01-05", "2026-01-04"}, {"2026-01-05", "2027-01-06"}, {"", "2026-01-04"}, {"2026-01-05", "x"}} {
			e.want(admin.do("POST", base+"/cycles", obj{"name": "x", "start_date": d[0], "end_date": d[1]}), 400)
		}
		e.want(admin.do("PATCH", base+"/cycles/"+cycle, obj{"name": "Satu hari", "start_date": "2026-01-05", "end_date": "2026-01-05"}), 204)
		d := admin.detail(p)
		if len(d.Cycles) != 1 || d.Cycles[0].Name != "Satu hari" || len(d.Modules) != 1 || len(d.Modules[0].Members) != 2 || *d.Modules[0].LeadID != member.id {
			t.Fatalf("%+v", d)
		}
		// Orang yang keluar dari ruang kerja dilepas dari modul.
		e.want(admin.do("DELETE", "/api/workspaces/"+ws+"/members/"+member.id, nil), 204)
		if m := admin.detail(p).Modules[0]; m.LeadID != nil || len(m.Members) != 1 {
			t.Fatalf("%+v", m)
		}
		e.want(admin.do("DELETE", base, nil), 204)
		if n := e.count("SELECT COUNT(*) FROM cycles") + e.count("SELECT COUNT(*) FROM modules"); n != 2 {
			t.Fatal(n)
		}
	})
}

func TestCycleIssues(t *testing.T) {
	each(t, func(t *testing.T, e *env) {
		a := e.signup("ani")
		p := a.project(a.workspace("tim"), "Sprintline", "public")
		q, states := "/api/projects/"+p, a.detail(p).States
		cycle, twin, module := a.cycle(p, "Sprint 1"), a.cycle(p, "Sprint 2"), a.module(p, "Kasir", obj{})
		v := a.issue(p, obj{"title": "x", "cycle_id": cycle})
		other := a.issue(p, obj{"title": "lain", "cycle_id": twin})
		edit := func(f obj) store.IssueDetail {
			t.Helper()
			f["version"] = parse[store.IssueDetail](e, a.do("GET", fmt.Sprint(q, "/issues/", v.Number), nil)).Version
			return parse[store.IssueDetail](e, e.want(a.do("PATCH", q+"/issues/"+v.ID, f), 200))
		}
		if *v.CycleID != cycle || v.ModuleID != nil || v.DoneAt != nil {
			t.Fatalf("%+v", v)
		}
		edit(obj{"module_id": module})
		edit(obj{"cycle_id": twin})

		// Waktu selesai dicatat dari semua jalan menuju status selesai, dan dihapus saat dibuka lagi.
		if v = edit(obj{"state_id": states[4].ID}); v.DoneAt == nil {
			t.Fatal("waktu selesai kosong")
		}
		first := *v.DoneAt
		if v = edit(obj{"title": "y"}); *v.DoneAt != first {
			t.Fatal("waktu selesai berubah")
		}
		move := func(state string) (out store.Issue) {
			t.Helper()
			for _, x := range parse[[]store.Issue](e, e.want(a.do("POST", q+"/issues/"+v.ID+"/move", obj{"state_id": state}), 200)) {
				if x.ID == v.ID {
					out = x
				}
			}
			return out
		}
		if move(states[2].ID).DoneAt != nil || move(states[4].ID).DoneAt == nil || move(states[5].ID).DoneAt != nil {
			t.Fatal("geseran tidak mencatat waktu selesai")
		}
		if d := a.issue(p, obj{"title": "langsung selesai", "state_id": states[4].ID}); d.DoneAt == nil {
			t.Fatal("tugas baru yang langsung selesai")
		}

		// Mengubah kelompok status dan menghapus sprint mengubah banyak tugas: browser lain memuat ulang.
		ch, _ := a.listen(p)
		next(t, ch)
		before := move(states[3].ID).Version
		next(t, ch)
		e.want(a.do("PATCH", q+"/states/"+states[3].ID, obj{"name": "Tayang", "color": "#112233", "group": "completed"}), 204)
		if got := next(t, ch); !strings.HasPrefix(got, "reload") {
			t.Fatal(got)
		}
		d := parse[store.IssueDetail](e, a.do("GET", fmt.Sprint(q, "/issues/", v.Number), nil))
		if d.DoneAt == nil || d.Version <= before {
			t.Fatalf("%+v", d)
		}
		e.want(a.do("DELETE", q+"/cycles/"+twin, nil), 204)
		if got := next(t, ch); !strings.HasPrefix(got, "reload") {
			t.Fatal(got)
		}
		e.want(a.do("DELETE", q+"/modules/"+module, nil), 204)
		d = parse[store.IssueDetail](e, a.do("GET", fmt.Sprint(q, "/issues/", v.Number), nil))
		if d.CycleID != nil || d.ModuleID != nil || e.count("SELECT COUNT(*) FROM issues WHERE id = '"+other.ID+"' AND version > 1") != 1 {
			t.Fatalf("%+v", d)
		}
		got := ""
		for _, x := range a.timeline(q + "/issues/" + v.ID).Activities {
			if x.Verb == "cycle" || x.Verb == "module" {
				got += x.Verb + ":" + x.Old + ">" + x.New + " "
			}
		}
		if got != "module:>Kasir cycle:Sprint 1>Sprint 2 " {
			t.Fatal(got)
		}
	})
}

// Tugas yang sudah selesai sebelum pembaruan mendapat perkiraan waktu selesai.
func TestDoneMigration(t *testing.T) {
	each(t, func(t *testing.T, e *env) {
		a := e.signup("ani")
		p := a.project(a.workspace("tim"), "Sprintline", "public")
		a.issue(p, obj{"title": "belum"})
		a.issue(p, obj{"title": "selesai", "state_id": a.detail(p).States[4].ID})
		if _, err := e.raw.Exec("UPDATE issues SET completed_at = NULL, updated_at = 123"); err != nil {
			t.Fatal(err)
		}
		src, err := os.ReadFile("../../migrations/sqlite/00004_cycles.sql")
		if err != nil {
			t.Fatal(err)
		}
		_, q, _ := strings.Cut(string(src), "UPDATE issues")
		q, _, _ = strings.Cut(q, ";")
		if _, err := e.raw.Exec("UPDATE issues" + q); err != nil {
			t.Fatal(err)
		}
		if e.count("SELECT COUNT(*) FROM issues WHERE completed_at = 123") != 1 || e.count("SELECT COUNT(*) FROM issues WHERE completed_at IS NULL") != 1 {
			t.Fatal("perkiraan salah")
		}
	})
}
