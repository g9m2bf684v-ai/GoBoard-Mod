-- +goose Up
-- 提前续期（type=1）与订阅覆盖（type=2）记录。时间保存为 Unix 秒，与参考实现一致。
CREATE TABLE new_period_log (
    id              BIGINT       NOT NULL AUTO_INCREMENT PRIMARY KEY,
    user_id         BIGINT       NOT NULL,
    type            TINYINT      NOT NULL,
    order_id        BIGINT       NULL,
    plan_id         BIGINT       NULL,
    new_plan_id     BIGINT       NULL,
    deduct_days     BIGINT       NOT NULL DEFAULT 0,
    old_expired_at  BIGINT       NOT NULL DEFAULT 0,
    new_expired_at  BIGINT       NOT NULL DEFAULT 0,
    u               BIGINT       NOT NULL DEFAULT 0,
    d               BIGINT       NOT NULL DEFAULT 0,
    transfer_enable BIGINT       NOT NULL DEFAULT 0,
    created_at      DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    KEY idx_period_log_user (user_id, created_at),
    KEY idx_period_log_type (type, created_at),
    KEY idx_period_log_order (order_id),
    KEY idx_period_log_plan (plan_id),
    KEY idx_period_log_new_plan (new_plan_id),
    CONSTRAINT fk_period_log_user FOREIGN KEY (user_id) REFERENCES user (id) ON DELETE CASCADE,
    CONSTRAINT fk_period_log_order FOREIGN KEY (order_id) REFERENCES orders (id) ON DELETE SET NULL
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4;

-- +goose Down
DROP TABLE new_period_log;
