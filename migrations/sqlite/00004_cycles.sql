-- +goose Up
CREATE TABLE cycles (
    id TEXT PRIMARY KEY,
    project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    start_date TEXT NOT NULL,
    end_date TEXT NOT NULL
);
CREATE INDEX cycles_project ON cycles(project_id);
CREATE TABLE modules (
    id TEXT PRIMARY KEY,
    project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    lead_id TEXT REFERENCES users(id) ON DELETE SET NULL,
    target_date TEXT
);
CREATE INDEX modules_project ON modules(project_id);
CREATE INDEX modules_lead ON modules(lead_id);
CREATE TABLE module_members (
    module_id TEXT NOT NULL REFERENCES modules(id) ON DELETE CASCADE,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    PRIMARY KEY (module_id, user_id)
);
CREATE INDEX module_members_user ON module_members(user_id);
ALTER TABLE issues ADD COLUMN cycle_id TEXT REFERENCES cycles(id) ON DELETE SET NULL;
ALTER TABLE issues ADD COLUMN module_id TEXT REFERENCES modules(id) ON DELETE SET NULL;
-- Waktu tugas masuk ke status berkelompok "completed", dipakai grafik burndown.
ALTER TABLE issues ADD COLUMN completed_at BIGINT;
CREATE INDEX issues_cycle ON issues(cycle_id);
CREATE INDEX issues_module ON issues(module_id);
-- Waktu selesai yang sebenarnya tidak tercatat sebelumnya. Perubahan terakhir adalah perkiraan terdekat.
UPDATE issues SET completed_at = updated_at WHERE state_id IN (SELECT id FROM states WHERE group_type = 'completed');

-- +goose Down
DROP INDEX issues_cycle;
DROP INDEX issues_module;
ALTER TABLE issues DROP COLUMN cycle_id;
ALTER TABLE issues DROP COLUMN module_id;
ALTER TABLE issues DROP COLUMN completed_at;
DROP TABLE module_members;
DROP TABLE modules;
DROP TABLE cycles;
