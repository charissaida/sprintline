// Package store adalah satu-satunya tempat SQL ditulis.
//
// Aturan: semua nilai dikirim sebagai parameter lewat tanda "?", tidak pernah
// digabungkan ke teks SQL. Urutan kunci selalu workspace -> undangan dan
// pengguna -> token, agar transaksi PostgreSQL tidak saling mengunci.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"sprintline/migrations"
)

var (
	ErrNotFound     = errors.New("tidak ditemukan")
	ErrForbidden    = errors.New("tidak diizinkan")
	ErrConflict     = errors.New("sudah dipakai")
	ErrLastAdmin    = errors.New("admin terakhir tidak dapat dihapus")
	ErrInvalidToken = errors.New("token tidak berlaku")
)

type Store struct {
	db *sql.DB
	pg bool
	conn
}

type querier interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// conn menyamakan cara pakai koneksi biasa dan transaksi di kedua database.
type conn struct {
	q  querier
	pg bool
}

func (c conn) bind(q string) string {
	if !c.pg {
		return q
	}
	var b strings.Builder
	n := 0
	for i := 0; i < len(q); i++ {
		if q[i] == '?' {
			n++
			b.WriteByte('$')
			b.WriteString(strconv.Itoa(n))
		} else {
			b.WriteByte(q[i])
		}
	}
	return b.String()
}

func (c conn) exec(ctx context.Context, q string, args ...any) (int64, error) {
	r, err := c.q.ExecContext(ctx, c.bind(q), args...)
	if err != nil {
		return 0, err
	}
	return r.RowsAffected()
}

func (c conn) row(ctx context.Context, q string, args ...any) *sql.Row {
	return c.q.QueryRowContext(ctx, c.bind(q), args...)
}

func (c conn) rows(ctx context.Context, q string, args ...any) (*sql.Rows, error) {
	return c.q.QueryContext(ctx, c.bind(q), args...)
}

// lock mengunci satu baris. SQLite tidak memerlukannya karena transaksinya BEGIN IMMEDIATE.
// table hanya boleh berupa konstanta di kode, bukan masukan pengguna.
func (c conn) lock(ctx context.Context, table, id string) error {
	q := "SELECT id FROM " + table + " WHERE id = ?"
	if c.pg {
		q += " FOR UPDATE"
	}
	return notFound(c.row(ctx, q, id).Scan(&id))
}

func Open(ctx context.Context, driver, url string) (*Store, error) {
	var db *sql.DB
	var err error
	switch driver {
	case "sqlite":
		if strings.ContainsAny(url, "?") {
			return nil, errors.New("DATABASE_URL sqlite harus berupa path berkas biasa")
		}
		if err = os.MkdirAll(filepath.Dir(url), 0o700); err != nil {
			return nil, err
		}
		db, err = sql.Open("sqlite", url+"?_txlock=immediate&_pragma=busy_timeout(10000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)&_pragma=synchronous(NORMAL)")
		if err == nil {
			db.SetMaxOpenConns(8)
			db.SetMaxIdleConns(2)
		}
	case "postgres":
		if err = requireTLS(url); err != nil {
			return nil, err
		}
		db, err = sql.Open("pgx", url)
		if err == nil {
			db.SetMaxOpenConns(20)
			db.SetMaxIdleConns(4)
			db.SetConnMaxLifetime(30 * time.Minute)
		}
	default:
		return nil, fmt.Errorf("DB_DRIVER tidak dikenal: %q", driver)
	}
	if err != nil {
		return nil, err
	}
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("membuka database: %w", err)
	}
	pg := driver == "postgres"
	return &Store{db: db, pg: pg, conn: conn{db, pg}}, nil
}

// requireTLS menolak server lain tanpa verifikasi sertifikat, karena password dan data bisa disadap di jalan.
func requireTLS(url string) error {
	c, err := pgconn.ParseConfig(url)
	if err != nil {
		return err
	}
	hosts := append([]*pgconn.FallbackConfig{{Host: c.Host, TLSConfig: c.TLSConfig}}, c.Fallbacks...)
	for _, h := range hosts {
		ip, _ := netip.ParseAddr(h.Host)
		local := h.Host == "localhost" || ip.IsLoopback() || strings.HasPrefix(h.Host, "/") // "/" berarti soket di komputer ini
		if !local && (h.TLSConfig == nil || h.TLSConfig.InsecureSkipVerify) {
			return errors.New("PostgreSQL di server lain wajib memakai sslmode=verify-full di DATABASE_URL")
		}
	}
	return nil
}

func (s *Store) Close() error                   { return s.db.Close() }
func (s *Store) Ping(ctx context.Context) error { return s.db.PingContext(ctx) }

func (s *Store) Migrate(ctx context.Context) error {
	dialect, dir := goose.DialectSQLite3, "sqlite"
	if s.pg {
		dialect, dir = goose.DialectPostgres, "postgres"
	}
	files, err := fs.Sub(migrations.FS, dir)
	if err != nil {
		return err
	}
	p, err := goose.NewProvider(dialect, s.db, files)
	if err != nil {
		return err
	}
	_, err = p.Up(ctx)
	return err
}

func (s *Store) tx(ctx context.Context, fn func(conn) error) error {
	t, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer t.Rollback()
	if err := fn(conn{t, s.pg}); err != nil {
		return err
	}
	return t.Commit()
}

func notFound(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

func isUnique(err error) bool {
	var p *pgconn.PgError
	if errors.As(err, &p) {
		return p.Code == "23505"
	}
	var l *sqlite.Error
	if errors.As(err, &l) {
		return l.Code() == sqlite3.SQLITE_CONSTRAINT_UNIQUE || l.Code() == sqlite3.SQLITE_CONSTRAINT_PRIMARYKEY
	}
	return false
}

func NewID() string { return uuid.Must(uuid.NewV7()).String() }

// ValidID menerima ID dari klien hanya jika berupa UUIDv7 dalam bentuk baku.
func ValidID(s string) bool {
	u, err := uuid.Parse(s)
	return err == nil && u.Version() == 7 && u.String() == s
}

func now() int64 { return time.Now().UnixMilli() }
