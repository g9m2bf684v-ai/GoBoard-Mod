-- +goose Up
-- IP 黑名单。ip 可以是单个 IP 或 CIDR（最多 /32 或 /128）。
-- source: manual / auto_ua / auto_login。expires_at 为空或过期表示已失效。
CREATE TABLE IF NOT EXISTS v2_ip_blacklist (
    id              BIGINT       NOT NULL AUTO_INCREMENT PRIMARY KEY,
    ip              VARCHAR(64)  CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    ip_region       VARCHAR(255) NOT NULL DEFAULT '',
    source          VARCHAR(32)  NOT NULL DEFAULT 'manual',
    reason          VARCHAR(255) NOT NULL DEFAULT '',
    hit_count       BIGINT       NOT NULL DEFAULT 0,
    last_blocked_at DATETIME     NULL,
    created_by      BIGINT       NULL,
    expires_at      DATETIME     NULL,
    created_at      DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at      DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    UNIQUE KEY uk_blacklist_ip (ip),
    KEY idx_blacklist_expires (expires_at),
    KEY idx_blacklist_source (source, created_at)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4;

-- +goose Down
DROP TABLE IF EXISTS v2_ip_blacklist;
