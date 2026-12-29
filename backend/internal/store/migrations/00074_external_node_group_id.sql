-- +goose Up
ALTER TABLE v2_server_external
    ADD COLUMN node_group_id BIGINT NULL AFTER visible,
    ADD KEY idx_external_node_group (node_group_id),
    ADD CONSTRAINT fk_external_node_group FOREIGN KEY (node_group_id)
        REFERENCES v2_external_node_group (id) ON DELETE SET NULL;

-- +goose Down
ALTER TABLE v2_server_external
    DROP FOREIGN KEY fk_external_node_group,
    DROP KEY idx_external_node_group,
    DROP COLUMN node_group_id;
