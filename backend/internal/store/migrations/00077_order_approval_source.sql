-- +goose Up
-- approval_source：payment、admin_create、admin_approve、balance、free_coupon；旧订单可为 NULL。
ALTER TABLE orders
    ADD COLUMN approval_source VARCHAR(16) CHARACTER SET ascii COLLATE ascii_bin NULL AFTER source;

-- +goose Down
ALTER TABLE orders
    DROP COLUMN approval_source;
