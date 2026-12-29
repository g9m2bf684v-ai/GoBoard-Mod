-- +goose Up
-- 全站余额明细按账户与变动类型筛选、按 id 倒序分页。
ALTER TABLE balance_log
    ADD KEY idx_balance_log_account_kind (account, kind, id);

-- +goose Down
ALTER TABLE balance_log
    DROP INDEX idx_balance_log_account_kind;
