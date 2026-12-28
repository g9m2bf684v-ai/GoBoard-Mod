-- +goose Up
-- 订单来源、原始 UA 与零退款字段。refund_amount 只为兼容旧接口字段保留，始终为 0。
ALTER TABLE orders
    ADD COLUMN source VARCHAR(255) NOT NULL DEFAULT '' AFTER user_email,
    ADD COLUMN raw_ua VARCHAR(255) NOT NULL DEFAULT '' AFTER source,
    ADD COLUMN refund_amount BIGINT NOT NULL DEFAULT 0 AFTER surplus_credit;

-- +goose Down
ALTER TABLE orders
    DROP COLUMN refund_amount,
    DROP COLUMN raw_ua,
    DROP COLUMN source;
