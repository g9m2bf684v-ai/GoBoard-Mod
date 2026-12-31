-- +goose Up
-- New external nodes default to the same 15-second probe interval as the DDNS
-- monitor. Existing rows keep their saved interval.
ALTER TABLE v2_server_external
    MODIFY COLUMN health_interval INT NOT NULL DEFAULT 15;

-- +goose Down
ALTER TABLE v2_server_external
    MODIFY COLUMN health_interval INT NOT NULL DEFAULT 60;
