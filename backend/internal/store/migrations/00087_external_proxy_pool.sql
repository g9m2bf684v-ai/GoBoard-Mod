-- +goose Up
-- 代理地址 now holds a multi-line proxy pool (direct links and subscription
-- URLs), so a 4096-character VARCHAR is too small. TEXT keeps legacy single
-- links byte-for-byte compatible.
ALTER TABLE v2_server_external
    MODIFY COLUMN proxy_url TEXT NOT NULL DEFAULT ('');

-- +goose Down
ALTER TABLE v2_server_external
    MODIFY COLUMN proxy_url VARCHAR(4096) NOT NULL DEFAULT '';
