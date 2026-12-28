// Package jobs menjalankan pekerjaan latar belakang dari tabel jobs.
package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"sprintline/internal/push"
	"sprintline/internal/storage"
	"sprintline/internal/store"
)

// Pusher dipenuhi oleh push.Sender.
type Pusher interface {
	Send(ctx context.Context, v push.Subscription, message []byte) error
}

type Worker struct {
	Store   *store.Store
	Mailer  Mailer
	BaseURL string
	Files   storage.Disk
	Push    Pusher
	wake    chan struct{}
}

func New(s *store.Store, m Mailer, baseURL string, files storage.Disk, p Pusher) *Worker {
	return &Worker{Store: s, Mailer: m, BaseURL: baseURL, Files: files, Push: p, wake: make(chan struct{}, 1)}
}

// Wake membuat job yang baru masuk langsung dikerjakan.
func (w *Worker) Wake() {
	select {
	case w.wake <- struct{}{}:
	default:
	}
}

// Run berhenti setelah ctx selesai dan pekerjaan yang sedang berjalan tuntas.
func (w *Worker) Run(ctx context.Context) {
	var wg sync.WaitGroup
	wg.Go(func() { w.loop(ctx, true, nil) })
	w.loop(ctx, false, w.wake)
	wg.Wait()
}

func (w *Worker) loop(ctx context.Context, push bool, wake chan struct{}) {
	poll, purge := time.NewTicker(5*time.Second), time.NewTicker(time.Hour)
	defer poll.Stop()
	defer purge.Stop()
	for {
		for ctx.Err() == nil {
			if worked, err := w.RunOne(ctx, push); err != nil {
				slog.Error("job", "error", err)
				break
			} else if !worked {
				break
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-poll.C:
		case <-wake:
		case <-purge.C:
			if push {
				continue
			}
			if err := w.Store.Purge(ctx); err != nil {
				slog.Error("pembersihan data", "error", err)
			}
		}
	}
}

func (w *Worker) RunOne(ctx context.Context, push bool) (bool, error) {
	j, err := w.Store.ClaimJob(ctx, push)
	if errors.Is(err, store.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	jobErr := w.handle(ctx, j)
	if jobErr != nil {
		slog.Warn("job gagal", "id", j.ID, "type", j.Type, "attempt", j.Attempts, "error", jobErr)
	}
	return true, w.Store.FinishJob(context.WithoutCancel(ctx), j, jobErr)
}

func (w *Worker) handle(ctx context.Context, j store.Job) error {
	switch j.Type {
	case store.JobPush:
		return w.push(ctx, j)
	case store.JobDigest:
		return w.digest(ctx, j)
	}
	if j.Type == store.JobDeleteFile {
		var key string
		if err := json.Unmarshal([]byte(j.Payload), &key); err != nil {
			return err
		}
		return w.Files.Delete(key)
	}
	if j.Type != store.JobEmail {
		return fmt.Errorf("jenis job tidak dikenal: %s", j.Type)
	}
	var e store.EmailJob
	if err := json.Unmarshal([]byte(j.Payload), &e); err != nil {
		return err
	}
	send := func(to, kind string, values ...any) error {
		m := mails[kind][0]
		if e.English {
			m = mails[kind][1]
		}
		return w.Mailer.Send(ctx, to, m.subject, fmt.Sprintf(m.body, values...))
	}
	if e.Kind == "invite" {
		inv, token, err := w.Store.RenewInvitationToken(ctx, e.InvitationID)
		if errors.Is(err, store.ErrInvalidToken) {
			return nil // sudah dicabut atau dipakai
		}
		if err != nil {
			return err
		}
		return send(inv.Email, "invite", inv.Workspace, w.BaseURL, token)
	}

	u, err := w.Store.UserByEmail(ctx, e.Email)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return err
	}
	exists := err == nil
	switch e.Kind {
	case store.PurposeSignup:
		if exists {
			return send(e.Email, "exists", w.BaseURL)
		}
	case store.PurposeMagic, store.PurposeReset:
		if !exists {
			return nil
		}
	default:
		return fmt.Errorf("jenis email tidak dikenal: %s", e.Kind)
	}
	token, err := w.Store.CreateAuthToken(ctx, e.Email, e.Kind, u.ID)
	if err != nil {
		return err
	}
	return send(e.Email, e.Kind, w.BaseURL, token)
}

type text struct{ subject, body string }

const (
	linkID = " (berlaku 30 menit, sekali pakai):\n%s/verify#%s\n\nAbaikan email ini jika Anda tidak memintanya.\n"
	linkEN = " (valid for 30 minutes, single use):\n%s/verify#%s\n\nIgnore this email if you did not request it.\n"
)

// mails berisi versi Indonesia lalu Inggris. Urutan isian %s di keduanya harus sama.
var mails = map[string][2]text{
	"invite": {
		{"Undangan bergabung di Sprintline", "Anda diundang ke ruang kerja \"%s\".\n\nBuka tautan ini untuk bergabung (berlaku 7 hari):\n%s/invite#%s\n"},
		{"Invitation to join Sprintline", "You are invited to the workspace \"%s\".\n\nOpen this link to join (valid for 7 days):\n%s/invite#%s\n"},
	},
	"digest": {
		{"Notifikasi baru di Sprintline", "Ini terjadi sejak Anda terakhir membuka Sprintline.\n\n%sUntuk berhenti menerima email ini, buka %s/settings\n"},
		{"New notifications in Sprintline", "This happened since you last opened Sprintline.\n\n%sTo stop receiving these emails, open %s/settings\n"},
	},
	"exists": {
		{"Anda sudah punya akun Sprintline", "Email ini sudah terdaftar. Silakan masuk di:\n%s/login\n\nJika lupa password, gunakan \"Lupa password\" di halaman tersebut.\n"},
		{"You already have a Sprintline account", "This email is already registered. Sign in at:\n%s/login\n\nIf you forgot your password, use \"Forgot password\" on that page.\n"},
	},
	store.PurposeSignup: {
		{"Selesaikan pendaftaran Sprintline", "Buka tautan ini untuk menyelesaikan pendaftaran" + linkID},
		{"Finish signing up for Sprintline", "Open this link to finish signing up" + linkEN},
	},
	store.PurposeMagic: {
		{"Tautan masuk Sprintline", "Buka tautan ini untuk masuk" + linkID},
		{"Your Sprintline sign-in link", "Open this link to sign in" + linkEN},
	},
	store.PurposeReset: {
		{"Atur ulang password Sprintline", "Buka tautan ini untuk membuat password baru" + linkID},
		{"Reset your Sprintline password", "Open this link to create a new password" + linkEN},
	},
}
