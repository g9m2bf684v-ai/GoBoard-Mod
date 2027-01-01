-- +goose Up
-- v2node 1.4.0 can report log, block and ban hits. Existing rows keep the
-- historical block action.
ALTER TABLE audit_log
    ADD COLUMN action VARCHAR(16) NOT NULL DEFAULT 'block' AFTER rule_id;

-- +goose Down
ALTER TABLE audit_log
    DROP COLUMN action;
