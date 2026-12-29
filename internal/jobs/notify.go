package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"sprintline/internal/push"
	"sprintline/internal/store"
)

// sentences berisi versi Indonesia lalu Inggris: pelaku, lalu kode tugas.
var sentences = map[string][2]string{
	store.NoteMention:  {"%s menyebut Anda di %s", "%s mentioned you in %s"},
	store.NoteAssigned: {"%s menugaskan %s kepada Anda", "%s assigned %s to you"},
	"page":             {"%s menyebut Anda di halaman %s", "%s mentioned you on a page in %s"},
	store.NoteComment:  {"%s berkomentar di %s", "%s commented on %s"},
}

func describe(n store.Notification, english bool) string {
	i, actor := 0, n.Actor
	if english {
		i = 1
	}
	if actor == "" {
		actor = [2]string{"Pengguna lama", "Former user"}[i]
	}
	if n.PageID != "" {
		return fmt.Sprintf(sentences["page"][i], actor, n.Identifier)
	}
	return fmt.Sprintf(sentences[n.Type][i], actor, fmt.Sprintf("%s-%d", n.Identifier, n.Number))
}

func path(n store.Notification) string {
	if n.PageID != "" {
		return fmt.Sprintf("/w/%s/%s/pages/%s", n.Workspace, n.Identifier, n.PageID)
	}
	return fmt.Sprintf("/w/%s/%s/%d", n.Workspace, n.Identifier, n.Number)
}

func (w *Worker) push(ctx context.Context, j store.Job) error {
	var p store.PushJob
	if err := json.Unmarshal([]byte(j.Payload), &p); err != nil {
		return err
	}
	t, err := w.Store.PushTarget(ctx, p)
	if errors.Is(err, store.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	message, err := json.Marshal(map[string]string{"title": describe(t.Note, t.English), "body": t.Note.Title, "url": path(t.Note), "tag": t.Note.IssueID + t.Note.PageID})
	if err != nil {
		return err
	}
	err = w.Push.Send(ctx, push.Subscription{Endpoint: t.Endpoint, P256dh: t.P256dh, Auth: t.Auth}, message)
	if errors.Is(err, push.ErrGone) {
		return w.Store.DropSubscription(ctx, p.Subscription)
	}
	return err
}

func (w *Worker) digest(ctx context.Context, j store.Job) error {
	var userID string
	if err := json.Unmarshal([]byte(j.Payload), &userID); err != nil {
		return err
	}
	u, list, err := w.Store.Digest(ctx, userID)
	if errors.Is(err, store.ErrNotFound) || err == nil && len(list) == 0 {
		return nil
	}
	if err != nil {
		return err
	}
	var b strings.Builder
	for _, n := range list {
		fmt.Fprintf(&b, "%s\n%s\n%s\n\n", describe(n, u.English), n.Title, w.BaseURL+path(n))
	}
	m := mails["digest"][store.Flag(u.English)]
	if err := w.Mailer.Send(ctx, u.Email, m.subject, fmt.Sprintf(m.body, b.String(), w.BaseURL)); err != nil {
		return err
	}
	return w.Store.DigestSent(ctx, list)
}
