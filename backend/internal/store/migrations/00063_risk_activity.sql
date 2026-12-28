-- +goose Up
-- 风控活动记录：同一用户、事件、IP、UA 按小时聚合。raw_ua 为截断到 255 的原始 UA。
-- 该表只追加，不参与节点业务查询。删除用户时保留记录并把 user_id 置空。
CREATE TABLE IF NOT EXISTS v2_risk_activity (
    id         BIGINT       NOT NULL AUTO_INCREMENT PRIMARY KEY,
    user_id    BIGINT       NULL,
    event_type VARCHAR(32)  CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    ip_address VARCHAR(45)  CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    ip_region  VARCHAR(255) NOT NULL DEFAULT '',
    raw_ua     VARCHAR(255) NOT NULL DEFAULT '',
    ua_hash    CHAR(64)     CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    hour_start DATETIME     NOT NULL,
    times      BIGINT       NOT NULL DEFAULT 1,
    first_at   DATETIME     NOT NULL,
    last_at    DATETIME     NOT NULL,
    created_at DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    UNIQUE KEY uk_risk_activity (user_id, event_type, ip_address, ua_hash, hour_start),
    KEY idx_risk_activity_type (event_type, hour_start),
    KEY idx_risk_activity_ip (ip_address, hour_start),
    KEY idx_risk_activity_user (user_id, hour_start),
    CONSTRAINT fk_risk_activity_user FOREIGN KEY (user_id) REFERENCES user (id) ON DELETE SET NULL
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4;

-- +goose Down
DROP TABLE IF EXISTS v2_risk_activity;
