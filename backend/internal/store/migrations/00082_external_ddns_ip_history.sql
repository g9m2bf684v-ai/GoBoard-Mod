-- +goose Up
-- IP change history for the "变更历史" dialog. A row is only written when a
-- successful DDNS sync changes the address of the A or AAAA record. Rows older
-- than 30 days are pruned by the hourly cleanup task.
CREATE TABLE v2_external_ddns_ip_history (
    id             BIGINT      NOT NULL AUTO_INCREMENT PRIMARY KEY,
    node_id        BIGINT      NOT NULL,
    record_type    VARCHAR(8)  NOT NULL DEFAULT 'A',
    old_ip         VARCHAR(64) NOT NULL DEFAULT '',
    new_ip         VARCHAR(64) NOT NULL DEFAULT '',
    port           INT         NOT NULL DEFAULT 0,
    trigger_source VARCHAR(16) NOT NULL DEFAULT 'schedule',
    changed_at     DATETIME    NOT NULL,
    created_at     DATETIME    NOT NULL DEFAULT CURRENT_TIMESTAMP,
    KEY idx_external_ddns_history_node_time (node_id, changed_at),
    KEY idx_external_ddns_history_time (changed_at)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4;

-- +goose Down
DROP TABLE v2_external_ddns_ip_history;
