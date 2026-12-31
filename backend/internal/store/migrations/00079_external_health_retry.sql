-- +goose Up
-- DDNS health retry state. A single failed probe is "retrying"; the next probe
-- time is stored so the admin UI can show the retry schedule. The value is
-- reset to NULL when the node is online or the failure is a configuration
-- error. Existing rows keep their current health state and default to NULL.
ALTER TABLE v2_server_external
    ADD COLUMN health_next_retry_at DATETIME NULL AFTER health_last_error;

-- +goose Down
ALTER TABLE v2_server_external
    DROP COLUMN health_next_retry_at;
