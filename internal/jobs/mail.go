package jobs

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"os"
	"path/filepath"
	"strings"
	"time"

	"sprintline/internal/config"
	"sprintline/internal/store"
)

type Mailer interface {
	Send(ctx context.Context, to, subject, body string) error
}

func NewMailer(c config.Config) Mailer {
	if c.SMTPHost == "" {
		return fileMailer{filepath.Join(c.DataDir, "outbox"), c.MailFrom}
	}
	return smtpMailer{c}
}

// message menolak baris baru di header agar penerima atau header lain tidak bisa disisipkan.
func message(from, to, subject, body string) (string, error) {
	if strings.ContainsAny(from+to+subject, "\r\n\x00") {
		return "", errors.New("header email tidak valid")
	}
	var b strings.Builder
	fmt.Fprintf(&b, "From: %s\r\nTo: %s\r\nSubject: %s\r\nDate: %s\r\nMIME-Version: 1.0\r\n", from, to,
		mime.QEncoding.Encode("utf-8", subject), time.Now().Format(time.RFC1123Z))
	b.WriteString("Content-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n")
	w := quotedprintable.NewWriter(&b)
	w.Write([]byte(body))
	w.Close()
	return b.String(), nil
}

// fileMailer dipakai saat SMTP belum diatur, untuk pengembangan lokal.
type fileMailer struct{ dir, from string }

func (m fileMailer) Send(_ context.Context, to, subject, body string) error {
	if _, err := message(m.from, to, subject, body); err != nil {
		return err
	}
	if err := os.MkdirAll(m.dir, 0o700); err != nil {
		return err
	}
	text := fmt.Sprintf("Kepada: %s\nPerihal: %s\n\n%s", to, subject, body)
	return os.WriteFile(filepath.Join(m.dir, store.NewID()+".txt"), []byte(text), 0o600)
}

type smtpMailer struct{ c config.Config }

func (m smtpMailer) Send(ctx context.Context, to, subject, body string) error {
	msg, err := message(m.c.MailFrom, to, subject, body)
	if err != nil {
		return err
	}
	from, err := mail.ParseAddress(m.c.MailFrom)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	nc, err := (&net.Dialer{}).DialContext(ctx, "tcp", net.JoinHostPort(m.c.SMTPHost, m.c.SMTPPort))
	if err != nil {
		return err
	}
	defer nc.Close()
	deadline, _ := ctx.Deadline()
	nc.SetDeadline(deadline)
	tlsConf := &tls.Config{ServerName: m.c.SMTPHost}
	implicit := m.c.SMTPPort == "465"
	if implicit {
		nc = tls.Client(nc, tlsConf)
	}
	cl, err := smtp.NewClient(nc, m.c.SMTPHost)
	if err != nil {
		return err
	}
	defer cl.Close()
	local := m.c.SMTPHost == "localhost" || m.c.SMTPHost == "127.0.0.1"
	if !implicit && !local { // penangkap email lokal tidak memakai TLS
		if ok, _ := cl.Extension("STARTTLS"); ok {
			if err := cl.StartTLS(tlsConf); err != nil {
				return err
			}
		} else {
			return errors.New("server SMTP tidak mendukung STARTTLS")
		}
	}
	if m.c.SMTPUser != "" {
		if err := cl.Auth(smtp.PlainAuth("", m.c.SMTPUser, m.c.SMTPPassword, m.c.SMTPHost)); err != nil {
			return err
		}
	}
	if err := cl.Mail(from.Address); err != nil {
		return err
	}
	if err := cl.Rcpt(to); err != nil {
		return err
	}
	w, err := cl.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write([]byte(msg)); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return cl.Quit()
}
