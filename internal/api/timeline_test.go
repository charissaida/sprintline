package api

import (
	"bytes"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"sprintline/internal/store"
)

func (c *client) timeline(q string) store.Timeline {
	c.e.t.Helper()
	return parse[store.Timeline](c.e, c.e.want(c.do("GET", q+"/timeline", nil), 200))
}

func (c *client) upload(q, id, name, content string) response {
	return c.do("POST", q+"/attachments?id="+id+"&name="+url.QueryEscape(name), content, "Content-Type", "application/octet-stream")
}

func (e *env) stored() int {
	list, _ := os.ReadDir(e.files)
	return len(list)
}

const png = "\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR"

func TestHTMLCleaned(t *testing.T) {
	each(t, func(t *testing.T, e *env) {
		a := e.signup("ani")
		p := a.project(a.workspace("tim"), "Sprintline", "public")
		for _, evil := range []string{
			`<script>alert(1)</script>`, `<img src=x onerror=alert(1)>`, `<svg onload=alert(1)>`, `<p onclick="alert(1)">a</p>`,
			`<a href="javascript:alert(1)">a</a>`, `<a href="JaVa&#x09;script:alert(1)">a</a>`, `<a href="data:text/html,<script>1</script>">a</a>`,
			`<a href="//jahat.test">a</a>`, `<iframe src="https://jahat.test"></iframe>`, `<style>*{display:none}</style>`, `<p style="position:fixed">a</p>`,
			`<form action="https://jahat.test"><input name=p></form>`, `<math><mi//xlink:href="data:x,<script>1</script>">`, `<p class="fixed inset-0">a</p>`,
			`<!--><script>alert(1)</script>-->`, `<noscript><p title="</noscript><img src=x onerror=alert(1)>">`, `<ol start="1 onclick=x"><li>a</li></ol>`,
		} {
			v := a.issue(p, obj{"title": "x", "description": evil + "<p>aman</p>"})
			q := "/api/projects/" + p + "/issues/" + v.ID
			c := parse[store.Comment](e, e.want(a.do("POST", q+"/comments", obj{"id": store.NewID(), "body": evil + "<p>aman</p>"}), 201))
			for _, got := range []string{v.Description, c.Body} {
				low := strings.ToLower(got)
				for _, bad := range []string{"<script", "<img", "<svg", "<iframe", "<style", "<form", "<input", "<math", "<noscript", "onclick=", "onerror=", "onload=", "style=", "class=", "href=", "title="} {
					if strings.Contains(strings.ReplaceAll(low, "&lt;", ""), bad) {
						t.Errorf("%q menjadi %q", evil, got)
					}
				}
				if !strings.Contains(got, "aman") {
					t.Errorf("isi hilang: %q menjadi %q", evil, got)
				}
			}
		}
		good := `<h3>Judul</h3><p><strong>a</strong> <em>b</em> <s>c</s> <u>d</u> <code>e</code><br>f</p><ol start="3"><li><p>g</p></li></ol><ul><li><p>h</p></li></ul><blockquote><p>i</p></blockquote><pre><code>j &lt; k</code></pre><hr>`
		v := a.issue(p, obj{"title": "x", "description": good})
		if v.Description != good {
			t.Errorf("berubah:\n%s\n%s", good, v.Description)
		}
		q := "/api/projects/" + p + "/issues/" + v.ID
		link := parse[store.Comment](e, e.want(a.do("POST", q+"/comments", obj{"id": store.NewID(), "body": `<p><a href="https://contoh.id/a?b=1&amp;c=2">x</a></p>`}), 201)).Body
		if !strings.Contains(link, `href="https://contoh.id/a?b=1&amp;c=2"`) || !strings.Contains(link, "noopener") || !strings.Contains(link, "_blank") {
			t.Error(link)
		}
		for _, v := range []string{"", "<p></p>", "<p> &nbsp; </p>", "<script>a</script>", "<p>" + strings.Repeat("a", 50000) + "</p>"} {
			e.want(a.do("POST", q+"/comments", obj{"id": store.NewID(), "body": v}), 400)
		}
	})
}

func TestTimelineAccess(t *testing.T) {
	each(t, func(t *testing.T, e *env) {
		admin, member, other, guest, outsider := e.signup("admin"), e.signup("member"), e.signup("lain"), e.signup("tamu"), e.signup("luar")
		ws := admin.workspace("tim")
		member.join(admin, ws, "member")
		other.join(admin, ws, "member")
		guest.join(admin, ws, "guest")
		p := admin.project(ws, "Satu", "public")
		base := "/api/projects/" + p
		e.want(admin.do("PUT", base+"/members/"+guest.id, obj{"role": "guest"}), 204)
		q := base + "/issues/" + admin.issue(p, obj{"title": "x"}).ID
		comment := func(c *client) string {
			id := store.NewID()
			e.want(c.do("POST", q+"/comments", obj{"id": id, "body": "<p>halo</p>"}), 201)
			return q + "/comments/" + id
		}
		mine, file := comment(member), store.NewID()
		e.want(member.upload(q, file, "a.png", png), 201)
		calls := []struct {
			method, path string
			body         any
		}{
			{"GET", q + "/timeline", nil}, {"POST", q + "/comments", obj{"id": store.NewID(), "body": "<p>x</p>"}},
			{"PATCH", mine, obj{"version": 1, "body": "<p>x</p>"}}, {"DELETE", mine, nil},
			{"POST", q + "/attachments?name=a&id=" + store.NewID(), "isi"}, {"GET", base + "/attachments/" + file, nil}, {"DELETE", q + "/attachments/" + file, nil},
		}
		for _, c := range calls {
			e.want(e.anon().do(c.method, c.path, c.body), 401)
			e.want(outsider.do(c.method, c.path, c.body), 404)
		}
		// Proyek sendiri tidak dapat dipakai untuk membuka data proyek lain.
		theirs := outsider.project(outsider.workspace("dua"), "Dua", "public")
		for _, c := range calls {
			e.want(outsider.do(c.method, strings.Replace(c.path, p, theirs, 1), c.body), 404)
		}
		if e.stored() != 1 {
			t.Fatalf("berkas dari orang luar tersimpan: %d", e.stored())
		}
		// Tamu boleh membaca dan berkomentar, tetapi tidak mengubah yang lain.
		own := comment(guest)
		guest.timeline(q)
		e.want(guest.do("GET", base+"/attachments/"+file, nil), 200)
		e.want(guest.do("PATCH", own, obj{"version": 1, "body": "<p>ubah</p>"}), 200)
		e.want(guest.upload(q, store.NewID(), "a", "x"), 403)
		e.want(guest.do("DELETE", q+"/attachments/"+file, nil), 403)
		e.want(guest.do("DELETE", mine, nil), 403)
		// Hanya penulis yang dapat mengubah. Admin proyek dapat menghapus.
		for _, c := range []*client{other, admin} {
			e.want(c.do("PATCH", mine, obj{"version": 1, "body": "<p>palsu</p>"}), 403)
		}
		e.want(other.do("DELETE", mine, nil), 403)
		e.want(other.do("DELETE", q+"/attachments/"+file, nil), 403)
		e.want(admin.do("DELETE", mine, nil), 204)
		e.want(admin.do("DELETE", q+"/attachments/"+file, nil), 204)
		e.want(guest.do("DELETE", own, nil), 204)
	})
}

func TestRaceComments(t *testing.T) {
	each(t, func(t *testing.T, e *env) {
		a, b := e.signup("ani"), e.signup("budi")
		ws := a.workspace("tim")
		b.join(a, ws, "member")
		p := a.project(ws, "Sprintline", "public")
		q := "/api/projects/" + p + "/issues/" + a.issue(p, obj{"title": "x"}).ID
		id := store.NewID()
		got := race(10, func(int) int { return a.do("POST", q+"/comments", obj{"id": id, "body": "<p>x</p>"}).status })
		if got[201] != 10 || e.count("SELECT COUNT(*) FROM issue_comments") != 1 {
			t.Fatal(got)
		}
		e.want(b.do("POST", q+"/comments", obj{"id": id, "body": "<p>y</p>"}), 409)
		q2 := "/api/projects/" + p + "/issues/" + a.issue(p, obj{"title": "y"}).ID
		e.want(a.do("POST", q2+"/comments", obj{"id": id, "body": "<p>y</p>"}), 409)
		got = race(10, func(i int) int {
			return a.do("PATCH", q+"/comments/"+id, obj{"version": 1, "body": fmt.Sprint("<p>", i, "</p>")}).status
		})
		if got[200] != 1 || got[409] != 9 {
			t.Fatal(got)
		}
		// Unggahan yang dikirim ulang tidak menggandakan data maupun berkas.
		file := store.NewID()
		got = race(6, func(int) int { return a.upload(q, file, "a.txt", "isi").status })
		if got[201] != 6 || e.stored() != 1 || e.count("SELECT COUNT(*) FROM attachments") != 1 {
			t.Fatal(got, e.stored())
		}
		e.want(b.upload(q, file, "b.txt", "lain"), 409)
		if e.stored() != 1 {
			t.Fatal("berkas yang ditolak tertinggal")
		}
	})
}

func TestActivities(t *testing.T) {
	each(t, func(t *testing.T, e *env) {
		a := e.signup("ani")
		p := a.project(a.workspace("tim"), "Sprintline", "public")
		d := a.detail(p)
		e.want(a.do("POST", "/api/projects/"+p+"/labels", obj{"name": "Bug", "color": "#ff0000"}), 204)
		label := a.detail(p).Labels[0].ID
		parent, v := a.issue(p, obj{"title": "induk"}), a.issue(p, obj{"title": "lama"})
		q := "/api/projects/" + p + "/issues/" + v.ID
		version := v.Version
		for _, change := range []obj{
			{"title": "baru"}, {"title": "baru"}, {"description": "<p>x</p>"}, {"priority": "high"}, {"state_id": d.States[2].ID}, {"assignees": []string{a.id}}, {"assignees": []string{}},
			{"labels": []string{label}}, {"start_date": "2026-01-01", "due_date": "2026-01-05"}, {"due_date": nil}, {"estimate": 3}, {"parent_id": parent.ID},
		} {
			change["version"] = version
			version = parse[store.Issue](e, e.want(a.do("PATCH", q, change), 200)).Version
		}
		e.want(a.do("POST", q+"/move", obj{"state_id": d.States[2].ID, "before_id": ""}), 200) // hanya urutan
		e.want(a.do("POST", q+"/move", obj{"state_id": d.States[4].ID, "before_id": ""}), 200)
		e.want(a.do("DELETE", "/api/projects/"+p+"/labels/"+label, nil), 204)
		got := ""
		for _, x := range a.timeline(q).Activities {
			if x.Actor != "ani" {
				t.Errorf("pelaku %q", x.Actor)
			}
			got += x.Verb + ":" + x.Old + ">" + x.New + "\n"
		}
		want := "title:lama>baru\ndescription:>\npriority:none>high\nstate:Rencana>Dikerjakan\nassignee:>ani\nassignee:ani>\nlabel:>Bug\n" +
			"start_date:>2026-01-01\ndue_date:>2026-01-05\ndue_date:2026-01-05>\nestimate:>3\nparent:>1\nstate:Dikerjakan>Selesai\n"
		if got != want {
			t.Errorf("riwayat:\n%s\nseharusnya:\n%s", got, want)
		}
	})
}

func TestProjectActivity(t *testing.T) {
	each(t, func(t *testing.T, e *env) {
		a, guest, outsider := e.signup("ani"), e.signup("tamu"), e.signup("luar")
		ws := a.workspace("tim")
		guest.join(a, ws, "guest")
		p, other := a.project(ws, "Satu", "public"), a.project(ws, "Dua", "public")
		q := "/api/projects/" + p + "/activity"
		e.want(guest.do("GET", q, nil), 404)
		e.want(a.do("PUT", "/api/projects/"+p+"/members/"+guest.id, obj{"role": "guest"}), 204)
		e.want(e.anon().do("GET", q, nil), 401)
		e.want(outsider.do("GET", q, nil), 404)
		a.issue(other, obj{"title": "rahasia"})
		v := a.issue(p, obj{"title": "x"})
		e.want(a.do("PATCH", "/api/projects/"+p+"/issues/"+v.ID, obj{"version": v.Version, "title": "y"}), 200)
		time.Sleep(2 * time.Millisecond)
		guest.comment("/api/projects/"+p+"/issues/"+v.ID, "<p>isi</p>")
		r := e.want(guest.do("GET", q, nil), 200)
		got := ""
		for _, x := range parse[[]store.ProjectActivity](e, r) {
			got += fmt.Sprintln(x.Actor, x.Verb, x.New, x.Number, x.Title)
		}
		if !strings.HasPrefix(got, "tamu comment  1 y\n") || !strings.Contains(got, "ani title y 1 y\n") || !strings.Contains(got, "ani created  1 y\n") || strings.Count(got, "\n") != 3 || strings.Contains(r.body, "isi") {
			t.Fatal(got)
		}
		for range 25 {
			a.issue(p, obj{"title": "banyak"})
		}
		if n := len(parse[[]store.ProjectActivity](e, e.want(a.do("GET", q, nil), 200))); n != 20 {
			t.Fatal(n)
		}
	})
}

func TestAttachments(t *testing.T) {
	each(t, func(t *testing.T, e *env) {
		a := e.signup("ani")
		p := a.project(a.workspace("tim"), "Sprintline", "public")
		v := a.issue(p, obj{"title": "x"})
		q := "/api/projects/" + p + "/issues/" + v.ID
		for _, c := range []struct{ name, content, saved, kind, show string }{
			{"foto é.png", png, "foto é.png", "image/png", "inline"},
			{"palsu.png", "<html><script>alert(1)</script>", "palsu.png", "application/octet-stream", "attachment"},
			{"gambar.svg", `<svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)"/>`, "gambar.svg", "application/octet-stream", "attachment"},
			{"../../.env", "x", ".env", "application/octet-stream", "attachment"},
			{`C:\rahasia\a"b.txt`, "x", `a"b.txt`, "application/octet-stream", "attachment"},
			{"a\r\nSet-Cookie: x=1\u202e.txt", "x", "aSet-Cookie: x=1.txt", "application/octet-stream", "attachment"},
			{"", "", "file", "application/octet-stream", "attachment"},
		} {
			f := parse[store.Attachment](e, e.want(a.upload(q, store.NewID(), c.name, c.content), 201))
			r := e.want(a.do("GET", "/api/projects/"+p+"/attachments/"+f.ID, nil), 200)
			if f.Name != c.saved || r.body != c.content || r.header.Get("Content-Type") != c.kind || !strings.HasPrefix(r.header.Get("Content-Disposition"), c.show) ||
				r.header.Get("X-Content-Type-Options") != "nosniff" || r.header.Get("Cache-Control") != "no-store" || r.header.Get("Set-Cookie") != "" {
				t.Errorf("%q: %+v %v", c.name, f, r.header)
			}
		}
		n := e.stored()
		big := bytes.Repeat([]byte("x"), maxFile+1)
		e.want(a.upload(q, store.NewID(), "besar", string(big)), 413)
		e.want(a.upload(q, "bukan-id", "x", "x"), 400)
		if e.stored() != n {
			t.Fatal("berkas yang ditolak tertinggal")
		}
		last := store.NewID()
		e.want(a.upload(q, last, "pas", string(big[1:])), 201)
		e.want(a.do("DELETE", q+"/attachments/"+last, nil), 204)
		e.drain()
		if e.stored() != n {
			t.Fatal("berkas tidak ikut terhapus")
		}
		// Berkas ikut terhapus bersama tugas dan proyeknya, tanpa menyentuh yang lain.
		second := a.issue(p, obj{"title": "y"})
		e.want(a.upload("/api/projects/"+p+"/issues/"+second.ID, store.NewID(), "a", "x"), 201)
		e.want(a.do("DELETE", q, nil), 204)
		e.drain()
		if e.stored() != 1 {
			t.Fatalf("tersisa %d berkas", e.stored())
		}
		e.want(a.do("DELETE", "/api/projects/"+p, nil), 204)
		e.drain()
		if e.stored() != 0 {
			t.Fatalf("tersisa %d berkas", e.stored())
		}
	})
}

// Deskripsi dari versi sebelumnya berupa teks biasa dan tidak boleh berubah arti menjadi HTML.
func TestDescriptionMigration(t *testing.T) {
	each(t, func(t *testing.T, e *env) {
		a := e.signup("ani")
		p := a.project(a.workspace("tim"), "Sprintline", "public")
		v, empty := a.issue(p, obj{"title": "x"}), a.issue(p, obj{"title": "y"})
		if _, err := e.raw.Exec("UPDATE issues SET description = 'a <b> & c\r\nd\n\ne' WHERE id = '" + v.ID + "'"); err != nil {
			t.Fatal(err)
		}
		dir := "sqlite"
		if strings.Contains(t.Name(), "postgres") {
			dir = "postgres"
		}
		src, err := os.ReadFile("../../migrations/" + dir + "/00003_timeline.sql")
		if err != nil {
			t.Fatal(err)
		}
		_, q, _ := strings.Cut(strings.ReplaceAll(string(src), "\r\n", "\n"), "UPDATE issues")
		q, _, _ = strings.Cut(q, "\n\n")
		if _, err := e.raw.Exec("UPDATE issues" + q); err != nil {
			t.Fatal(err)
		}
		for n, want := range map[int]string{v.Number: "<p>a &lt;b&gt; &amp; c<br>d</p><p>e</p>", empty.Number: ""} {
			got := parse[store.IssueDetail](e, e.want(a.do("GET", fmt.Sprint("/api/projects/", p, "/issues/", n), nil), 200)).Description
			if got != want {
				t.Errorf("%q, seharusnya %q", got, want)
			}
		}
	})
}
