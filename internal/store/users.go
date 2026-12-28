package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"sprintline/internal/auth"
)

const (
	SessionTTL = 30 * 24 * time.Hour
	TokenTTL   = 30 * time.Minute

	PurposeSignup = "signup"
	PurposeMagic  = "magic"
	PurposeReset  = "reset"
)

type User struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Email        string `json:"email"`
	PasswordHash string `json:"-"`
	EmailOff     bool   `json:"email_off"`
	English      bool   `json:"-"`
}

func (s *Store) UserByEmail(ctx context.Context, email string) (User, error) {
	return userByEmail(ctx, s.conn, email)
}

func userByEmail(ctx context.Context, c conn, email string) (u User, err error) {
	err = c.row(ctx, "SELECT id, name, email, password_hash FROM users WHERE email = ?", email).
		Scan(&u.ID, &u.Name, &u.Email, &u.PasswordHash)
	return u, notFound(err)
}

func (s *Store) UserBySession(ctx context.Context, token string) (u User, err error) {
	err = s.row(ctx, `SELECT u.id, u.name, u.email, u.password_hash, u.email_off, u.english FROM sessions s
		JOIN users u ON u.id = s.user_id WHERE s.token_hash = ? AND s.expires_at > ?`, auth.HashToken(token), now()).
		Scan(&u.ID, &u.Name, &u.Email, &u.PasswordHash, &u.EmailOff, &u.English)
	return u, notFound(err)
}

// Login membuat sesi hanya jika password belum berubah sejak diperiksa. Tanpa
// kunci ini, login yang berpapasan dengan reset password bisa lolos.
func (s *Store) Login(ctx context.Context, u User) (token string, err error) {
	err = s.tx(ctx, func(c conn) error {
		if err := c.lock(ctx, "users", u.ID); err != nil {
			return err
		}
		var current string
		if err := c.row(ctx, "SELECT password_hash FROM users WHERE id = ?", u.ID).Scan(&current); err != nil {
			return err
		}
		if current != u.PasswordHash {
			return ErrForbidden
		}
		token, err = createSession(ctx, c, u.ID)
		return err
	})
	return token, err
}

func createSession(ctx context.Context, c conn, userID string) (string, error) {
	token, hash := auth.NewToken()
	t := now()
	_, err := c.exec(ctx, "INSERT INTO sessions (id, user_id, token_hash, expires_at, created_at) VALUES (?, ?, ?, ?, ?)",
		NewID(), userID, hash, t+SessionTTL.Milliseconds(), t)
	return token, err
}

func (s *Store) Logout(ctx context.Context, token string) error {
	_, err := s.exec(ctx, "DELETE FROM sessions WHERE token_hash = ?", auth.HashToken(token))
	return err
}

type AuthToken struct {
	Email   string `json:"email"`
	Purpose string `json:"purpose"`
}

// CreateAuthToken dipanggil saat email dikirim, sehingga token asli tidak pernah tersimpan.
func (s *Store) CreateAuthToken(ctx context.Context, email, purpose, userID string) (string, error) {
	token, hash := auth.NewToken()
	uid := sql.NullString{String: userID, Valid: userID != ""}
	_, err := s.exec(ctx, "INSERT INTO auth_tokens (id, user_id, email, purpose, token_hash, expires_at) VALUES (?, ?, ?, ?, ?, ?)",
		NewID(), uid, email, purpose, hash, now()+TokenTTL.Milliseconds())
	return token, err
}

func (s *Store) CheckAuthToken(ctx context.Context, token string) (AuthToken, error) {
	var a AuthToken
	err := s.row(ctx, "SELECT email, purpose FROM auth_tokens WHERE token_hash = ? AND used_at IS NULL AND expires_at > ?",
		auth.HashToken(token), now()).Scan(&a.Email, &a.Purpose)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrInvalidToken
	}
	return a, err
}

// CompleteAuth memakai token tepat satu kali, menerapkan tujuannya, lalu membuat sesi.
func (s *Store) CompleteAuth(ctx context.Context, token string, a AuthToken, name, passwordHash string) (session string, err error) {
	err = s.tx(ctx, func(c conn) error {
		var u User
		if a.Purpose != PurposeSignup {
			if u, err = userByEmail(ctx, c, a.Email); err != nil {
				return err
			}
			if err := c.lock(ctx, "users", u.ID); err != nil {
				return err
			}
		}
		t := now()
		n, err := c.exec(ctx, `UPDATE auth_tokens SET used_at = ?
			WHERE token_hash = ? AND purpose = ? AND email = ? AND used_at IS NULL AND expires_at > ?`,
			t, auth.HashToken(token), a.Purpose, a.Email, t)
		if err != nil {
			return err
		}
		if n != 1 {
			return ErrInvalidToken
		}
		switch a.Purpose {
		case PurposeSignup:
			u.ID = NewID()
			_, err = c.exec(ctx, "INSERT INTO users (id, name, email, email_verified_at, password_hash, created_at) VALUES (?, ?, ?, ?, ?, ?)",
				u.ID, name, a.Email, t, passwordHash, t)
		case PurposeReset:
			if _, err = c.exec(ctx, "UPDATE users SET password_hash = ? WHERE id = ?", passwordHash, u.ID); err == nil {
				_, err = c.exec(ctx, "DELETE FROM sessions WHERE user_id = ?", u.ID)
			}
			if err == nil {
				_, err = c.exec(ctx, "UPDATE auth_tokens SET used_at = ? WHERE email = ? AND used_at IS NULL", t, a.Email)
			}
		}
		if err != nil {
			return err
		}
		session, err = createSession(ctx, c, u.ID)
		return err
	})
	if isUnique(err) || errors.Is(err, ErrNotFound) {
		err = ErrInvalidToken
	}
	return session, err
}
