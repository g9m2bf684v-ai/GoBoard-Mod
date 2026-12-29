-- +goose Up
-- 余额明细按时间统计与后续按时间范围清理。
ALTER TABLE balance_log
    ADD KEY idx_balance_log_created (created_at);

-- +goose Down
ALTER TABLE balance_log
    DROP INDEX idx_balance_log_created;
