-- +goose Up
-- 登录会话到设备行的映射。目标 GoBoard 可以同一设备多次登录，踢出设备时必须
-- 注销该设备下的所有会话；没有到 session 的外键，注销会话后由设备服务清理。
CREATE TABLE IF NOT EXISTS v2_user_device_sessions (
    session_id     BIGINT NOT NULL PRIMARY KEY,
    device_row_id  BIGINT NOT NULL,
    user_id        BIGINT NOT NULL,
    created_at     DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    KEY idx_device_session_row (device_row_id),
    KEY idx_device_session_user (user_id),
    CONSTRAINT fk_device_session_row FOREIGN KEY (device_row_id) REFERENCES v2_user_devices (id) ON DELETE CASCADE
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4;

-- +goose Down
DROP TABLE IF EXISTS v2_user_device_sessions;
