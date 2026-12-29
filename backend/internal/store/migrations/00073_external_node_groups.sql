-- +goose Up
CREATE TABLE v2_external_node_group (
    id         BIGINT      NOT NULL AUTO_INCREMENT PRIMARY KEY,
    name       VARCHAR(64) NOT NULL,
    sort       INT         NOT NULL DEFAULT 0,
    created_at DATETIME    NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME    NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    UNIQUE KEY uk_external_node_group_name (name)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4;

ALTER TABLE v2_server_external
    ADD COLUMN node_group_id BIGINT NULL AFTER show,
    ADD KEY idx_external_node_group (node_group_id),
    ADD CONSTRAINT fk_external_node_group FOREIGN KEY (node_group_id)
        REFERENCES v2_external_node_group (id) ON DELETE SET NULL;

-- +goose Down
ALTER TABLE v2_server_external
    DROP FOREIGN KEY fk_external_node_group,
    DROP KEY idx_external_node_group,
    DROP COLUMN node_group_id;

DROP TABLE v2_external_node_group;
