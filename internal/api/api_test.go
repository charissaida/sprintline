package api

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"testing/fstest"

	"sprintline/internal/config"
	"sprintline/internal/jobs"
	"sprintline/internal/storage"
	"sprintline/internal/store"
)

type mail struct{ to, subject, body string }

type fakeMailer struct {
	mu   sync.Mutex
	sent []mail
}

func (f *fakeMailer) Send(_ context.Context, to, subject, body string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, mail{to, subject, body})
	return nil
}

type env struct {
	t      *testing.T
	srv    *httptest.Server
	store  *store.Store
	raw    *sql.DB
	mail   *fakeMailer
	push   *fakePush
	worker *jobs.Worker
	files  string
}

type client struct {
	e      *env
	cookie string
	id     string
	email  string
}

// each menjalankan pengujian yang sama di SQLite dan PostgreSQL.
func each(t *testing.T, fn func(t *testing.T, e *env)) {
	t.Run("sqlite", func(t *testing.T) {
		t.Parallel()
		fn(t, newEnv(t, "sqlite", filepath.Join(t.TempDir(), "test.db")))
	})
	t.Run("postgres", func(t *testing.T) {
		base := os.Getenv("TEST_POSTGRES_URL")
		if base == "" {
			if os.Getenv("CI") != "" {
				t.Fatal("TEST_POSTGRES_URL wajib diatur di CI")
			}
			t.Skip("TEST_POSTGRES_URL tidak diatur")
		}
		t.Parallel()
		admin, err := sql.Open("pgx", base)
		if err != nil {
			t.Fatal(err)
		}
		schema := "t_" + strings.ReplaceAll(store.NewID(), "-", "")
		if _, err := admin.Exec("CREATE SCHEMA " + schema); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { admin.Exec("DROP SCHEMA " + schema + " CASCADE"); admin.Close() })
		u, _ := url.Parse(base)
		q := u.Query()
		q.Set("search_path", schema)
		u.RawQuery = q.Encode()
		fn(t, newEnv(t, "postgres", u.String()))
	})
}

func newEnv(t *testing.T, driver, dsn string) *env {
	t.Helper()
	ctx := context.Background()
	st, err := store.Open(ctx, driver, dsn)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	name := map[string]string{"sqlite": "sqlite", "postgres": "pgx"}[driver]
	raw, err := sql.Open(name, dsn)
	if err != nil {
		t.Fatal(err)
	}
	m, p := &fakeMailer{}, &fakePush{}
	cfg := config.Config{DataDir: t.TempDir(), BaseURL: "https://sprintline.test", TrustedProxies: []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")}}
	w := jobs.New(st, m, cfg.BaseURL, storage.New(cfg.FilesDir()), p)
	files := fstest.MapFS{"index.html": {Data: []byte("<!doctype html><title>x</title>")}}
	e := &env{t: t, store: st, raw: raw, mail: m, push: p, worker: w, files: cfg.FilesDir()}
	e.srv = httptest.NewServer(New(cfg, st, func() {}, "kunci", files))
	t.Cleanup(func() { e.srv.Close(); raw.Close(); st.Close() })
	return e
}

type response struct {
	status int
	body   string
	header http.Header
}

var ipCounter struct {
	sync.Mutex
	n int
}

// do memakai IP berbeda tiap permintaan agar batas per IP tidak mengganggu pengujian lain.
func (c *client) do(method, path string, body any, hdr ...string) response {
	ipCounter.Lock()
	ipCounter.n++
	n := ipCounter.n
	ipCounter.Unlock()
	var r io.Reader
	switch b := body.(type) {
	case nil:
	case string:
		r = strings.NewReader(b)
	default:
		j, _ := json.Marshal(b)
		r = bytes.NewReader(j)
	}
	req, err := http.NewRequest(method, c.e.srv.URL+path, r)
	if err != nil {
		panic(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Forwarded-For", fmt.Sprintf("10.%d.%d.%d", n>>16&255, n>>8&255, n&255))
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	if c.cookie != "" {
		req.Header.Set("Cookie", cookieName+"="+c.cookie)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		c.e.t.Error(err)
		return response{}
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	for _, k := range res.Cookies() {
		if k.Name == cookieName {
			c.cookie = k.Value
		}
	}
	return response{res.StatusCode, string(b), res.Header}
}

func (e *env) anon() *client { return &client{e: e} }

func (e *env) want(r response, status int) response {
	e.t.Helper()
	if r.status != status {
		e.t.Fatalf("status %d, seharusnya %d: %s", r.status, status, r.body)
	}
	return r
}

func (e *env) drain() {
	e.t.Helper()
	for {
		ok, err := e.worker.RunOne(context.Background(), false)
		pushed, err2 := e.worker.RunOne(context.Background(), true)
		if err := errors.Join(err, err2); err != nil {
			e.t.Fatal(err)
		}
		if !ok && !pushed {
			return
		}
	}
}

var linkPattern = regexp.MustCompile(`https://sprintline\.test/(?:verify|invite)#(\S+)`)

func (e *env) lastToken(to string) string {
	e.t.Helper()
	e.drain()
	e.mail.mu.Lock()
	defer e.mail.mu.Unlock()
	for i := len(e.mail.sent) - 1; i >= 0; i-- {
		if e.mail.sent[i].to == to {
			if m := linkPattern.FindStringSubmatch(e.mail.sent[i].body); m != nil {
				return m[1]
			}
		}
	}
	e.t.Fatalf("tidak ada tautan untuk %s", to)
	return ""
}

const password = "kata-sandi-panjang"

type obj = map[string]any

func (e *env) emailToken(email, purpose string) string {
	e.t.Helper()
	e.want(e.anon().do("POST", "/api/auth/email", obj{"email": email, "purpose": purpose}), 202)
	return e.lastToken(email)
}

func (e *env) signup(name string) *client {
	e.t.Helper()
	c := e.anon()
	c.email = name + "@contoh.id"
	token := e.emailToken(c.email, "signup")
	e.want(c.do("POST", "/api/auth/complete", obj{"token": token, "name": name, "password": password}), 200)
	u, err := e.store.UserByEmail(context.Background(), c.email)
	if err != nil {
		e.t.Fatal(err)
	}
	c.id = u.ID
	return c
}

func (c *client) workspace(slug string) string {
	c.e.t.Helper()
	id := store.NewID()
	c.e.want(c.do("POST", "/api/workspaces", obj{"id": id, "name": slug}), 201)
	return id
}

func (c *client) link(ws, role string, uses int) string {
	c.e.t.Helper()
	r := c.e.want(c.do("POST", "/api/workspaces/"+ws+"/invitations", obj{"role": role, "max_uses": uses}), 201)
	var out struct{ URL string }
	json.Unmarshal([]byte(r.body), &out)
	return linkPattern.FindStringSubmatch(out.URL)[1]
}

func (e *env) count(q string) (n int) {
	e.t.Helper()
	if err := e.raw.QueryRow(q).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

// race menjalankan n permintaan serentak dan menghitung status jawabannya.
func race(n int, fn func(i int) int) map[int]int {
	start, out := make(chan struct{}), make([]int, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() { <-start; out[i] = fn(i) })
	}
	close(start)
	wg.Wait()
	m := map[int]int{}
	for _, s := range out {
		m[s]++
	}
	return m
}
