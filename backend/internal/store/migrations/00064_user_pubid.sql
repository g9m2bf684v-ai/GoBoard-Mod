-- +goose Up
-- 公开用户 ID：只在 User/Staff API 中暴露，Admin 及内部查询继续使用 user.id。
-- 为 NULL 时由服务启动/首次访问补全，随机 31 位正整数，避免连续可枚举。
ALTER TABLE user
    ADD COLUMN pubid BIGINT UNSIGNED NULL AFTER id,
    ADD UNIQUE KEY uk_user_pubid (pubid);

-- +goose Down
ALTER TABLE user
    DROP INDEX uk_user_pubid,
    DROP COLUMN pubid;
