-- +goose Up
-- approved_by 是最终完成审批的人工账号（Admin/Staff）；支付回调、余额支付、
-- 优惠券等自动路径可以为 NULL。旧订单保持 NULL。
ALTER TABLE orders
    ADD COLUMN approved_by BIGINT NULL AFTER approval_source,
    ADD KEY idx_orders_approved_by (approved_by);

-- +goose Down
ALTER TABLE orders
    DROP KEY idx_orders_approved_by,
    DROP COLUMN approved_by;
