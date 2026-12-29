-- +goose Up
-- 外部节点：配置由面板保存并直接用于订阅下发；DDNS/健康检查由轻量后台任务按节点周期执行。
CREATE TABLE v2_server_external (
    id                     BIGINT       NOT NULL AUTO_INCREMENT PRIMARY KEY,
    name                   VARCHAR(255) NOT NULL,
    group_ids              JSON         NOT NULL,
    plan_ids               JSON         NOT NULL,
    config                 JSON         NOT NULL,
    visible                 BOOLEAN      NOT NULL DEFAULT TRUE,
    sort                   INT          NOT NULL DEFAULT 0,
    allow_private          BOOLEAN      NOT NULL DEFAULT FALSE,
    ddns_enabled           BOOLEAN      NOT NULL DEFAULT FALSE,
    ddns_domain            VARCHAR(253) NOT NULL DEFAULT '',
    ddns_source_domain     VARCHAR(253) NOT NULL DEFAULT '',
    ddns_update_url        VARCHAR(512) NOT NULL DEFAULT '',
    cf_api_token           VARCHAR(255) NOT NULL DEFAULT '',
    cf_zone_id             VARCHAR(64)  NOT NULL DEFAULT '',
    ddns_record_type       VARCHAR(8)   NOT NULL DEFAULT 'v4',
    ddns_interval          INT          NOT NULL DEFAULT 360,
    ddns_last_ip           VARCHAR(64)  NOT NULL DEFAULT '',
    ddns_last_ipv6         VARCHAR(64)  NOT NULL DEFAULT '',
    ddns_last_sync_at      DATETIME     NULL,
    ddns_last_error        VARCHAR(512) NOT NULL DEFAULT '',
    health_enabled         BOOLEAN      NOT NULL DEFAULT TRUE,
    health_mode            VARCHAR(16)  NOT NULL DEFAULT 'tcp',
    health_url             VARCHAR(512) NOT NULL DEFAULT '',
    health_interval        INT          NOT NULL DEFAULT 60,
    health_timeout_ms      INT          NOT NULL DEFAULT 3000,
    health_state           VARCHAR(16)  NOT NULL DEFAULT '',
    health_alert           BOOLEAN      NOT NULL DEFAULT FALSE,
    health_fail_count      INT          NOT NULL DEFAULT 0,
    health_last_check_at   DATETIME     NULL,
    health_last_latency_ms INT          NOT NULL DEFAULT 0,
    health_last_error      VARCHAR(512) NOT NULL DEFAULT '',
    created_at             DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at             DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    KEY idx_external_visible_sort (visible, sort, id),
    KEY idx_external_ddns_due (ddns_enabled, ddns_last_sync_at),
    KEY idx_external_health_due (health_enabled, health_last_check_at)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4;

-- +goose Down
DROP TABLE v2_server_external;
