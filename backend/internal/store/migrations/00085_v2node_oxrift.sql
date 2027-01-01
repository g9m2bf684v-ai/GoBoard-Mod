-- +goose Up
-- Oxrift v0.0.7 (v2node 1.4.0) native routing policy fields. These are per-node
-- JSON documents validated by the admin API before they are stored.
ALTER TABLE v2node_node
    ADD COLUMN oxrift_routing JSON NULL,
    ADD COLUMN oxrift_multiplex JSON NULL,
    ADD COLUMN oxrift_tuic JSON NULL;

-- +goose Down
ALTER TABLE v2node_node
    DROP COLUMN oxrift_routing,
    DROP COLUMN oxrift_multiplex,
    DROP COLUMN oxrift_tuic;
