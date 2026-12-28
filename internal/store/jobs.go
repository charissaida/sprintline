package store

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

const (
	JobEmail = "email"
	// JobDeleteFile berisi kunci satu berkas lampiran yang datanya sudah dihapus.
	JobDeleteFile = "delete_file"
	JobLease      = 2 * time.Minute
	maxAttempts   = 8
)

type Job struct {
	ID       string
	Type     string
	Payload  string
	Attempts int
}

// EmailJob sengaja tidak memuat token: token dibuat saat email dikirim.
type EmailJob struct {
	Kind         string `json:"kind"`
	Email        string `json:"email"`
	InvitationID string `json:"invitation_id,omitempty"`
	English      bool   `json:"english,omitempty"`
}

func (s *Store) EnqueueEmail(ctx context.Context, j EmailJob) error {
	return enqueue(ctx, s.conn, JobEmail, j, 0)
}

func enqueue(ctx context.Context, c conn, typ string, payload any, after time.Duration) error {
	b, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	_, err = c.exec(ctx, "INSERT INTO jobs (id, type, payload_json, run_at) VALUES (?, ?, ?, ?)", NewID(), typ, string(b), now()+after.Milliseconds())
	return err
}

// ClaimJob mengambil satu job. Job milik proses yang mati diambil lagi setelah JobLease,
// sehingga handler harus aman dijalankan lebih dari sekali. Push diambil terpisah, karena
// layanan push yang lambat tidak boleh menahan email masuk.
func (s *Store) ClaimJob(ctx context.Context, push bool) (Job, error) {
	kind := "type <> 'push'"
	if push {
		kind = "type = 'push'"
	}
	for {
		var j Job
		t := now()
		stale := t - JobLease.Milliseconds()
		err := s.row(ctx, `SELECT id, type, payload_json, attempts FROM jobs
			WHERE `+kind+` AND finished_at IS NULL AND run_at <= ? AND (locked_at IS NULL OR locked_at < ?) ORDER BY run_at, id LIMIT 1`, t, stale).
			Scan(&j.ID, &j.Type, &j.Payload, &j.Attempts)
		if err != nil {
			return j, notFound(err)
		}
		n, err := s.exec(ctx, `UPDATE jobs SET locked_at = ?, attempts = attempts + 1
			WHERE id = ? AND attempts = ? AND finished_at IS NULL AND (locked_at IS NULL OR locked_at < ?)`, t, j.ID, j.Attempts, stale)
		if err != nil {
			return j, err
		}
		if n == 1 {
			j.Attempts++
			return j, nil
		}
	}
}

// FinishJob mencatat hasil. Kegagalan dicoba lagi dengan jeda yang makin panjang.
func (s *Store) FinishJob(ctx context.Context, j Job, jobErr error) error {
	if jobErr == nil {
		_, err := s.exec(ctx, "UPDATE jobs SET finished_at = ?, locked_at = NULL, last_error = '' WHERE id = ? AND attempts = ?", now(), j.ID, j.Attempts)
		return err
	}
	msg := jobErr.Error()
	if len(msg) > 500 {
		msg = strings.ToValidUTF8(msg[:500], "")
	}
	if j.Attempts >= maxAttempts {
		_, err := s.exec(ctx, "UPDATE jobs SET finished_at = ?, locked_at = NULL, last_error = ? WHERE id = ? AND attempts = ?", now(), msg, j.ID, j.Attempts)
		return err
	}
	delay := (15 * time.Second << (j.Attempts - 1)).Milliseconds()
	_, err := s.exec(ctx, "UPDATE jobs SET run_at = ?, locked_at = NULL, last_error = ? WHERE id = ? AND attempts = ?", now()+delay, msg, j.ID, j.Attempts)
	return err
}

// Purge menghapus data yang sudah tidak berlaku.
func (s *Store) Purge(ctx context.Context) error {
	t, day := now(), (24 * time.Hour).Milliseconds()
	_, e1 := s.exec(ctx, "DELETE FROM sessions WHERE expires_at < ?", t)
	_, e2 := s.exec(ctx, "DELETE FROM auth_tokens WHERE expires_at < ?", t-day)
	_, e3 := s.exec(ctx, "DELETE FROM jobs WHERE finished_at < ?", t-7*day)
	_, e4 := s.exec(ctx, "DELETE FROM notifications WHERE created_at < ?", t-90*day)
	return errors.Join(e1, e2, e3, e4)
}
