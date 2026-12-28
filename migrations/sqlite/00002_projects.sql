-- +goose Up
CREATE TABLE projects (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    identifier TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    network_type TEXT NOT NULL CHECK (network_type IN ('public', 'private')),
    next_issue_number INTEGER NOT NULL DEFAULT 1,
    created_at BIGINT NOT NULL,
    UNIQUE (workspace_id, identifier)
);
CREATE TABLE project_members (
    project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role TEXT NOT NULL CHECK (role IN ('admin', 'member', 'guest')),
    PRIMARY KEY (project_id, user_id)
);
CREATE INDEX project_members_user ON project_members(user_id);
CREATE TABLE states (
    id TEXT PRIMARY KEY,
    project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    color TEXT NOT NULL,
    group_type TEXT NOT NULL CHECK (group_type IN ('backlog', 'unstarted', 'started', 'completed', 'cancelled')),
    sequence INTEGER NOT NULL
);
CREATE INDEX states_project ON states(project_id);
CREATE TABLE labels (
    id TEXT PRIMARY KEY,
    project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    color TEXT NOT NULL,
    UNIQUE (project_id, name)
);
-- description masih teks biasa. Editor kaya teks di Tahap 3 akan mengubahnya menjadi HTML.
CREATE TABLE issues (
    id TEXT PRIMARY KEY,
    project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    sequence_id INTEGER NOT NULL,
    title TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    state_id TEXT NOT NULL REFERENCES states(id) DEFERRABLE INITIALLY DEFERRED,
    priority TEXT NOT NULL CHECK (priority IN ('urgent', 'high', 'medium', 'low', 'none')),
    estimate_point INTEGER,
    sort_order DOUBLE PRECISION NOT NULL,
    parent_id TEXT REFERENCES issues(id) ON DELETE SET NULL DEFERRABLE INITIALLY DEFERRED,
    start_date TEXT,
    target_date TEXT,
    version INTEGER NOT NULL DEFAULT 1,
    created_by TEXT REFERENCES users(id) ON DELETE SET NULL,
    created_at BIGINT NOT NULL,
    updated_at BIGINT NOT NULL,
    UNIQUE (project_id, sequence_id)
);
CREATE INDEX issues_board ON issues(project_id, state_id, sort_order);
CREATE INDEX issues_state ON issues(state_id);
CREATE INDEX issues_parent ON issues(parent_id);
CREATE TABLE issue_assignees (
    issue_id TEXT NOT NULL REFERENCES issues(id) ON DELETE CASCADE,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    PRIMARY KEY (issue_id, user_id)
);
CREATE INDEX issue_assignees_user ON issue_assignees(user_id);
CREATE TABLE issue_labels (
    issue_id TEXT NOT NULL REFERENCES issues(id) ON DELETE CASCADE,
    label_id TEXT NOT NULL REFERENCES labels(id) ON DELETE CASCADE,
    PRIMARY KEY (issue_id, label_id)
);
CREATE INDEX issue_labels_label ON issue_labels(label_id);

-- +goose Down
DROP TABLE issue_labels;
DROP TABLE issue_assignees;
DROP TABLE issues;
DROP TABLE labels;
DROP TABLE states;
DROP TABLE project_members;
DROP TABLE projects;
