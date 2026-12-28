-- +goose Up
-- 员工角色：员工登录后只能访问 /api/v1/staff，客户范围由 user.inviter_id = 员工 ID 限定。
ALTER TABLE user
    ADD COLUMN is_staff BOOLEAN NOT NULL DEFAULT FALSE AFTER is_admin;

-- +goose Down
ALTER TABLE user
    DROP COLUMN is_staff;
