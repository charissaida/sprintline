package store

import (
	"context"
	"database/sql"
)

type Cycle struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	StartDate string `json:"start_date"`
	EndDate   string `json:"end_date"`
}

type Module struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	LeadID     *string  `json:"lead_id"`
	TargetDate *string  `json:"target_date"`
	Members    []string `json:"members"`
}

const maxCycles = 200 // berlaku juga untuk modul

func cycles(ctx context.Context, c conn, projectID string) ([]Cycle, error) {
	rows, err := c.rows(ctx, "SELECT id, name, start_date, end_date FROM cycles WHERE project_id = ? ORDER BY start_date DESC, id DESC", projectID)
	return collect(rows, err, func(r *sql.Rows, v *Cycle) error { return r.Scan(&v.ID, &v.Name, &v.StartDate, &v.EndDate) })
}

func modules(ctx context.Context, c conn, projectID string) ([]Module, error) {
	rows, err := c.rows(ctx, "SELECT id, name, lead_id, target_date FROM modules WHERE project_id = ? ORDER BY name, id", projectID)
	list, err := collect(rows, err, func(r *sql.Rows, v *Module) error {
		v.Members = []string{}
		return r.Scan(&v.ID, &v.Name, &v.LeadID, &v.TargetDate)
	})
	if err != nil {
		return list, err
	}
	at := map[string]*Module{}
	for i := range list {
		at[list[i].ID] = &list[i]
	}
	type pair struct{ module, user string }
	rows, err = c.rows(ctx, "SELECT x.module_id, x.user_id FROM module_members x JOIN modules m ON m.id = x.module_id WHERE m.project_id = ? ORDER BY x.user_id", projectID)
	all, err := collect(rows, err, func(r *sql.Rows, v *pair) error { return r.Scan(&v.module, &v.user) })
	for _, v := range all {
		if m := at[v.module]; m != nil {
			m.Members = append(m.Members, v.user)
		}
	}
	return list, err
}

// room menolak data baru jika proyek sudah penuh. table selalu konstanta di kode.
func room(ctx context.Context, c conn, table, projectID string, max int, message InvalidError) error {
	var n int
	if err := c.row(ctx, "SELECT COUNT(*) FROM "+table+" WHERE project_id = ?", projectID).Scan(&n); err != nil {
		return err
	}
	if n >= max {
		return message
	}
	return nil
}

func (s *Store) SaveCycle(ctx context.Context, userID, projectID string, v Cycle) error {
	return s.inProject(ctx, userID, projectID, RoleMember, func(c conn, _ Project) error {
		if v.ID != "" {
			return affected(c.exec(ctx, "UPDATE cycles SET name = ?, start_date = ?, end_date = ? WHERE id = ? AND project_id = ?", v.Name, v.StartDate, v.EndDate, v.ID, projectID))
		}
		if err := room(ctx, c, "cycles", projectID, maxCycles, InvalidError("Satu proyek maksimal memiliki 200 sprint.")); err != nil {
			return err
		}
		_, err := c.exec(ctx, "INSERT INTO cycles (id, project_id, name, start_date, end_date) VALUES (?, ?, ?, ?, ?)", NewID(), projectID, v.Name, v.StartDate, v.EndDate)
		return err
	})
}

func (s *Store) SaveModule(ctx context.Context, userID, projectID string, v Module) error {
	return s.inProject(ctx, userID, projectID, RoleMember, func(c conn, p Project) error {
		v.Members = unique(v.Members)
		ids := v.Members
		if v.LeadID != nil {
			ids = append([]string{*v.LeadID}, ids...)
		}
		if err := haveAccess(ctx, c, p, ids, InvalidError("Penanggung jawab dan anggota modul harus memiliki akses ke proyek.")); err != nil {
			return err
		}
		if v.ID != "" {
			if err := affected(c.exec(ctx, "UPDATE modules SET name = ?, lead_id = ?, target_date = ? WHERE id = ? AND project_id = ?", v.Name, v.LeadID, v.TargetDate, v.ID, projectID)); err != nil {
				return err
			}
			if _, err := c.exec(ctx, "DELETE FROM module_members WHERE module_id = ?", v.ID); err != nil {
				return err
			}
		} else {
			if err := room(ctx, c, "modules", projectID, maxCycles, InvalidError("Satu proyek maksimal memiliki 200 modul.")); err != nil {
				return err
			}
			v.ID = NewID()
			if _, err := c.exec(ctx, "INSERT INTO modules (id, project_id, name, lead_id, target_date) VALUES (?, ?, ?, ?, ?)", v.ID, projectID, v.Name, v.LeadID, v.TargetDate); err != nil {
				return err
			}
		}
		for _, id := range v.Members {
			if _, err := c.exec(ctx, "INSERT INTO module_members (module_id, user_id) VALUES (?, ?)", v.ID, id); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) DeleteCycle(ctx context.Context, userID, projectID, id string) error {
	return s.deleteGroup(ctx, userID, projectID, id, "cycles", "cycle_id")
}

func (s *Store) DeleteModule(ctx context.Context, userID, projectID, id string) error {
	return s.deleteGroup(ctx, userID, projectID, id, "modules", "module_id")
}

// deleteGroup melepas tugasnya lebih dulu dengan menaikkan versi, agar browser lain menerima perubahannya.
func (s *Store) deleteGroup(ctx context.Context, userID, projectID, id, table, column string) error {
	return s.inProject(ctx, userID, projectID, RoleMember, func(c conn, _ Project) error {
		if _, err := c.exec(ctx, "UPDATE issues SET "+column+" = NULL, version = version + 1 WHERE "+column+" = ? AND project_id = ?", id, projectID); err != nil {
			return err
		}
		return affected(c.exec(ctx, "DELETE FROM "+table+" WHERE id = ? AND project_id = ?", id, projectID))
	})
}

// stampDone menyamakan completed_at dengan kelompok status. Pindah antarstatus selesai tidak mengubah waktunya.
// where selalu konstanta di kode.
func stampDone(ctx context.Context, c conn, where, id string) error {
	_, err := c.exec(ctx, `UPDATE issues SET completed_at = CASE WHEN (SELECT s.group_type FROM states s WHERE s.id = issues.state_id) = 'completed'
		THEN COALESCE(completed_at, ?) END WHERE `+where, now(), id)
	return err
}
