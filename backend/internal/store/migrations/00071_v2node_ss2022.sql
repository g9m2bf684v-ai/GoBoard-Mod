-- +goose Up
-- v2node 的 Shadowsocks 2022 用户密钥派生模式。standard 使用 GoBoard/soga 的
-- base64(SHA-256(uuid)[:n])；v2node 使用 base64(uuid[:n])，仅对启用了该兼容
-- 模式的节点改变订阅密码，不影响现有 soga/Clash 节点。
ALTER TABLE v2node_node
    ADD COLUMN ss2022_mode VARCHAR(16) NOT NULL DEFAULT 'standard' AFTER audit_enable;

-- +goose Down
ALTER TABLE v2node_node
    DROP COLUMN ss2022_mode;
