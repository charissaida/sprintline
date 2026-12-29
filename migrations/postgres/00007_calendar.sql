-- +goose Up
ALTER TABLE views DROP CONSTRAINT views_layout_check;
ALTER TABLE views ADD CONSTRAINT views_layout_check CHECK (layout IN ('list', 'board', 'table', 'calendar', 'gantt'));

-- +goose Down
UPDATE views SET layout = 'list' WHERE layout IN ('calendar', 'gantt');
ALTER TABLE views DROP CONSTRAINT views_layout_check;
ALTER TABLE views ADD CONSTRAINT views_layout_check CHECK (layout IN ('list', 'board', 'table'));
