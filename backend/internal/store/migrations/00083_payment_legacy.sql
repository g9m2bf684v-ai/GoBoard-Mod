-- +goose Up
-- 旧 V2Board/V3Board 支付回调地址包含 payment.uuid，跨系统后 uuid 不再暴露在
-- GoBoard 的随机 token 中。导入时保留旧字段，兼容层才能把旧回调映射到新支付方式。
ALTER TABLE payment
    ADD COLUMN legacy_uuid VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL DEFAULT '',
    ADD COLUMN legacy_method VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL DEFAULT '',
    ADD KEY idx_payment_legacy_uuid (legacy_uuid),
    ADD KEY idx_payment_legacy_method (legacy_method);

-- +goose Down
ALTER TABLE payment
    DROP KEY idx_payment_legacy_uuid,
    DROP KEY idx_payment_legacy_method,
    DROP COLUMN legacy_uuid,
    DROP COLUMN legacy_method;
