-- +goose Up
-- SQLite tidak dapat mengubah CHECK, jadi tabelnya disalin.
ALTER TABLE views RENAME TO views_old;
CREATE TABLE views (
    id TEXT PRIMARY KEY,
    project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    layout TEXT NOT NULL CHECK (layout IN ('list', 'board', 'table', 'calendar', 'gantt')),
    filters_json TEXT NOT NULL,
    access_type TEXT NOT NULL CHECK (access_type IN ('public', 'private')),
    created_by TEXT REFERENCES users(id) ON DELETE SET NULL
);
INSERT INTO views SELECT id, project_id, name, layout, filters_json, access_type, created_by FROM views_old;
DROP TABLE views_old;
CREATE INDEX views_project ON views(project_id);
CREATE INDEX views_creator ON views(created_by);

-- +goose Down
ALTER TABLE views RENAME TO views_old;
CREATE TABLE views (
    id TEXT PRIMARY KEY,
    project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    layout TEXT NOT NULL CHECK (layout IN ('list', 'board', 'table')),
    filters_json TEXT NOT NULL,
    access_type TEXT NOT NULL CHECK (access_type IN ('public', 'private')),
    created_by TEXT REFERENCES users(id) ON DELETE SET NULL
);
INSERT INTO views SELECT id, project_id, name, CASE WHEN layout IN ('calendar', 'gantt') THEN 'list' ELSE layout END, filters_json, access_type, created_by FROM views_old;
DROP TABLE views_old;
CREATE INDEX views_project ON views(project_id);
CREATE INDEX views_creator ON views(created_by);
