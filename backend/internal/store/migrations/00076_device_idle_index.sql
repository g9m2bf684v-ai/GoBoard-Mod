-- +goose Up
-- 空闲设备清理按状态、会话和时间筛选；订阅设备没有 session_id。
CREATE INDEX idx_device_idle ON v2_user_devices (status, session_id, last_active_at);

-- +goose Down
DROP INDEX idx_device_idle ON v2_user_devices;
