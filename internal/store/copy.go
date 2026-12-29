package store

import (
	"context"
	"fmt"
	"strings"
)

// copyTables diurutkan agar tabel yang dirujuk diisi lebih dulu. Pengujian
// memastikan setiap tabel baru ikut didaftarkan di sini.
var copyTables = []string{
	"users", "sessions", "auth_tokens", "workspaces", "workspace_members", "invitations",
	"projects", "project_members", "states", "labels", "cycles", "modules", "module_members", "issues", "issue_assignees", "issue_labels",
	"issue_comments", "issue_activities", "attachments", "pages", "views", "notifications", "push_subscriptions", "jobs",
}

// CopyTo menyalin seluruh data ke database lain yang masih kosong. Semuanya atau tidak sama sekali.
func (s *Store) CopyTo(ctx context.Context, dst *Store, report func(table string, rows int)) error {
	return s.tx(ctx, func(from conn) error { // transaksi sumber menahan penulisan lain
		return dst.tx(ctx, func(to conn) error {
			for _, t := range copyTables {
				var n int
				if err := to.row(ctx, "SELECT COUNT(*) FROM "+t).Scan(&n); err != nil {
					return err
				}
				if n > 0 {
					return fmt.Errorf("database tujuan tidak kosong: tabel %s berisi %d baris", t, n)
				}
			}
			for _, t := range copyTables {
				n, err := copyTable(ctx, from, to, t)
				if err != nil {
					return fmt.Errorf("menyalin %s: %w", t, err)
				}
				var got int
				if err := to.row(ctx, "SELECT COUNT(*) FROM "+t).Scan(&got); err != nil {
					return err
				}
				if got != n {
					return fmt.Errorf("jumlah baris %s berbeda: %d dan %d", t, n, got)
				}
				report(t, n)
			}
			return nil
		})
	})
}

func copyTable(ctx context.Context, from, to conn, table string) (int, error) {
	rows, err := from.rows(ctx, "SELECT * FROM "+table)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return 0, err
	}
	insert := "INSERT INTO " + table + " (" + strings.Join(cols, ", ") + ") VALUES (?" + strings.Repeat(", ?", len(cols)-1) + ")"
	n := 0
	for rows.Next() {
		vals, ptrs := make([]any, len(cols)), make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return n, err
		}
		if _, err := to.exec(ctx, insert, vals...); err != nil {
			return n, err
		}
		n++
	}
	return n, rows.Err()
}
