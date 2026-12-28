// Package config membaca pengaturan dari environment variable dan berkas .env.
package config

import (
	"bufio"
	"errors"
	"fmt"
	"net/mail"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

type Config struct {
	BaseURL        string
	ListenAddr     string
	DataDir        string
	DBDriver       string
	DatabaseURL    string
	SMTPHost       string
	SMTPPort       string
	SMTPUser       string
	SMTPPassword   string
	MailFrom       string
	TrustedProxies []netip.Prefix
}

// FilesDir berisi lampiran.
func (c Config) FilesDir() string { return filepath.Join(c.DataDir, "files") }

// Load memvalidasi pengaturan sejak awal agar salah konfigurasi tidak lolos ke produksi.
func Load() (Config, error) {
	if err := loadDotEnv(".env"); err != nil {
		return Config{}, err
	}
	c := Config{
		BaseURL:      strings.TrimRight(env("BASE_URL", "http://localhost:8080"), "/"),
		ListenAddr:   env("LISTEN_HOST", "127.0.0.1") + ":" + env("PORT", "8080"),
		DataDir:      env("DATA_DIR", "./data"),
		DBDriver:     env("DB_DRIVER", "sqlite"),
		DatabaseURL:  env("DATABASE_URL", ""),
		SMTPHost:     env("SMTP_HOST", ""),
		SMTPPort:     env("SMTP_PORT", "587"),
		SMTPUser:     env("SMTP_USER", ""),
		SMTPPassword: env("SMTP_PASSWORD", ""),
		MailFrom:     env("MAIL_FROM", "Sprintline <no-reply@localhost>"),
	}
	u, err := url.Parse(c.BaseURL)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return c, errors.New("BASE_URL harus berupa alamat http:// atau https://")
	}
	if h := u.Hostname(); u.Scheme == "http" && h != "localhost" && h != "127.0.0.1" && h != "::1" && !strings.HasSuffix(h, ".localhost") {
		return c, errors.New("BASE_URL wajib https:// selain untuk localhost")
	}
	if c.DBDriver == "sqlite" && c.DatabaseURL == "" {
		c.DatabaseURL = filepath.Join(c.DataDir, "sprintline.db")
	}
	if c.DBDriver == "postgres" && c.DatabaseURL == "" {
		return c, errors.New("DATABASE_URL wajib diisi untuk postgres")
	}
	if _, err := mail.ParseAddress(c.MailFrom); err != nil {
		return c, fmt.Errorf("MAIL_FROM tidak valid: %w", err)
	}
	for _, s := range strings.Split(env("TRUSTED_PROXIES", ""), ",") {
		if s = strings.TrimSpace(s); s == "" {
			continue
		}
		p, err := netip.ParsePrefix(s)
		if err != nil {
			a, err2 := netip.ParseAddr(s)
			if err2 != nil {
				return c, fmt.Errorf("TRUSTED_PROXIES tidak valid: %q", s)
			}
			p = netip.PrefixFrom(a, a.BitLen())
		}
		c.TrustedProxies = append(c.TrustedProxies, p)
	}
	return c, nil
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// loadDotEnv tidak menimpa variabel yang sudah diatur di sistem.
func loadDotEnv(path string) error {
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || line[0] == '#' {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		if len(v) >= 2 && (v[0] == '"' || v[0] == '\'') && v[len(v)-1] == v[0] {
			v = v[1 : len(v)-1]
		}
		if _, exists := os.LookupEnv(k); !exists {
			os.Setenv(k, v)
		}
	}
	return sc.Err()
}
