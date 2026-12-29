-- +goose Up
-- 子网站（代理站）：一个员工账号对应一个独立域名/员工后台路径，权限保存在 JSON 中。
-- 停用后只撤销子站域名与自定义路径，员工账号和 inviter_id 客户范围保持不变。
CREATE TABLE staff_site (
    id                 BIGINT       NOT NULL AUTO_INCREMENT PRIMARY KEY,
    staff_id           BIGINT       NOT NULL,
    domain             VARCHAR(253) NOT NULL,
    staff_path         VARCHAR(32)  NOT NULL,
    enabled            BOOLEAN      NOT NULL DEFAULT TRUE,
    commission_percent TINYINT UNSIGNED NOT NULL DEFAULT 0,
    permissions        JSON         NOT NULL DEFAULT (JSON_OBJECT()),
    created_at         DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at         DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    UNIQUE KEY uk_staff_site_staff (staff_id),
    UNIQUE KEY uk_staff_site_domain (domain),
    UNIQUE KEY uk_staff_site_path (staff_path),
    KEY idx_staff_site_enabled (enabled),
    CONSTRAINT fk_staff_site_staff FOREIGN KEY (staff_id) REFERENCES user (id) ON DELETE CASCADE
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4;

-- +goose Down
DROP TABLE staff_site;
