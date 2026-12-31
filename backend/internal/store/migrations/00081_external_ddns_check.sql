-- +goose Up
-- Per-check history for the DDNS health monitor. The worker writes one row
-- per probe; the UI derives the 24-hour uptime and the heartbeat bars from
-- these rows. Rows older than 48 hours are pruned by the hourly cleanup task.
CREATE TABLE v2_external_ddns_check (
    id          BIGINT       NOT NULL AUTO_INCREMENT PRIMARY KEY,
    node_id     BIGINT       NOT NULL,
    checked_at  DATETIME     NOT NULL,
    ok          BOOLEAN      NOT NULL DEFAULT FALSE,
    status      VARCHAR(16)  NOT NULL DEFAULT '',
    latency_ms  INT          NOT NULL DEFAULT 0,
    error       VARCHAR(512) NOT NULL DEFAULT '',
    created_at  DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    KEY idx_external_ddns_check_node_time (node_id, checked_at),
    KEY idx_external_ddns_check_time (checked_at)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4;

-- +goose Down
DROP TABLE v2_external_ddns_check;
