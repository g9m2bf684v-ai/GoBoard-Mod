-- +goose Up
-- 设备管理（与 youyiboard 1.0.63+ 的设备名额行为对应）。target GoBoard 的登录会话在
-- session 表；device.session_id 关联其最近一次登录，踢出设备时同步删除该会话。
-- 1.0.63 之后不再产生新的 cooldown，保留该列用于读取旧记录；踢出设备时清空。
CREATE TABLE IF NOT EXISTS v2_user_devices (
    id             BIGINT       NOT NULL AUTO_INCREMENT PRIMARY KEY,
    user_id        BIGINT       NOT NULL,
    device_id      VARCHAR(191) NOT NULL,
    session_id     BIGINT       NULL,
    name           VARCHAR(100) NOT NULL DEFAULT '',
    platform       VARCHAR(32)  NOT NULL DEFAULT '',
    ua             VARCHAR(255) NOT NULL DEFAULT '',
    ip             VARCHAR(64)  NOT NULL DEFAULT '',
    source         VARCHAR(16)  NOT NULL DEFAULT '',
    status         TINYINT      NOT NULL DEFAULT 1,
    login_at       DATETIME     NULL,
    last_active_at DATETIME     NULL,
    logout_at      DATETIME     NULL,
    logout_type    VARCHAR(16)  NULL,
    cooldown_until DATETIME     NULL,
    created_at     DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at     DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    UNIQUE KEY uk_device_user (user_id, device_id),
    KEY idx_device_user_status (user_id, status, last_active_at),
    KEY idx_device_session (session_id),
    CONSTRAINT fk_device_user FOREIGN KEY (user_id) REFERENCES user (id) ON DELETE CASCADE
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4;

-- +goose Down
DROP TABLE IF EXISTS v2_user_devices;
