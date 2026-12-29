package store

import (
	"context"
	"database/sql"
	"errors"
)

type NewIssue struct {
	ID string `json:"id"`
	IssueFields
}

// ImportIssues menyimpan satu bagian impor, seluruhnya atau tidak sama sekali. Aman dikirim
// ulang dengan ID yang sama. Penanggung jawab tidak dikabari, agar impor besar tidak
// membanjiri kotak masuk mereka.
func (s *Store) ImportIssues(ctx context.Context, userID, projectID string, list []NewIssue) error {
	err := s.inProject(ctx, userID, projectID, RoleMember, func(c conn, p Project) error {
		for _, v := range list {
			cur, err := issueByID(ctx, c, projectID, v.ID)
			if err == nil {
				if cur.CreatedBy == nil || *cur.CreatedBy != userID {
					return ErrConflict
				}
				continue
			}
			if !errors.Is(err, ErrNotFound) {
				return err
			}
			if err := insertIssue(ctx, c, p, userID, v.ID, v.IssueFields); err != nil {
				return err
			}
		}
		return nil
	})
	if isUnique(err) { // ID dipakai tugas di proyek lain
		return ErrConflict
	}
	return err
}

// ExportIssues mengembalikan satu halaman tugas beserta deskripsi dan komentarnya menurut ID tugas.
func (s *Store) ExportIssues(ctx context.Context, userID, projectID string, after, limit int) ([]IssueDetail, map[string][]Comment, error) {
	if _, err := s.Project(ctx, userID, projectID); err != nil {
		return nil, nil, err
	}
	rows, err := s.rows(ctx, "SELECT "+issueColumns+", i.description, u.sequence_id FROM issues i LEFT JOIN issues u ON u.id = i.parent_id WHERE i.project_id = ? AND i.sequence_id > ? ORDER BY i.sequence_id LIMIT ?", projectID, after, limit)
	list, err := collect(rows, err, func(r *sql.Rows, v *IssueDetail) error {
		return r.Scan(append(v.fields(), &v.Description, &v.Parent)...)
	})
	if err != nil || len(list) == 0 {
		return list, nil, err
	}
	const where = "i.project_id = ? AND i.sequence_id > ? AND i.sequence_id <= ?"
	args := []any{projectID, after, list[len(list)-1].Number}
	plain := make([]Issue, len(list))
	for i := range list {
		plain[i] = list[i].Issue
	}
	if err := attach(ctx, s.conn, plain, where, args...); err != nil {
		return nil, nil, err
	}
	for i := range list {
		list[i].Issue = plain[i]
	}
	type entry struct {
		issue string
		Comment
	}
	rows, err = s.rows(ctx, `SELECT x.issue_id, COALESCE(u.name, ''), x.body_html, x.created_at FROM issue_comments x JOIN issues i ON i.id = x.issue_id
		LEFT JOIN users u ON u.id = x.author_id WHERE `+where+" ORDER BY x.created_at, x.id", args...)
	all, err := collect(rows, err, func(r *sql.Rows, v *entry) error { return r.Scan(&v.issue, &v.Author, &v.Body, &v.CreatedAt) })
	comments := map[string][]Comment{}
	for _, v := range all {
		comments[v.issue] = append(comments[v.issue], v.Comment)
	}
	return list, comments, err
}
