-- +goose Up
ALTER TABLE v2_server_external
    ADD COLUMN doh_conf_url VARCHAR(512) NOT NULL DEFAULT '' AFTER ddns_update_url,
    ADD COLUMN proxy_dns_url VARCHAR(512) NOT NULL DEFAULT '' AFTER doh_conf_url,
    ADD COLUMN proxy_url VARCHAR(4096) NOT NULL DEFAULT '' AFTER proxy_dns_url;

-- +goose Down
ALTER TABLE v2_server_external
    DROP COLUMN proxy_url,
    DROP COLUMN proxy_dns_url,
    DROP COLUMN doh_conf_url;
