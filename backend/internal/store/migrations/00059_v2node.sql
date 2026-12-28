-- +goose Up
-- 节点机（v2node machine mode）与可由 v2node 运行的节点。
CREATE TABLE node_machine (
    id                BIGINT       NOT NULL AUTO_INCREMENT PRIMARY KEY,
    name              VARCHAR(64)  NOT NULL,
    token_hash        CHAR(64)     CHARACTER SET ascii COLLATE ascii_bin NULL,
    enroll_hash       CHAR(64)     CHARACTER SET ascii COLLATE ascii_bin NULL,
    enroll_expires_at DATETIME     NULL,
    enrolled_at       DATETIME     NULL,
    hostname          VARCHAR(255) NOT NULL DEFAULT '',
    version           VARCHAR(64)  NOT NULL DEFAULT '',
    ip                VARCHAR(64)  NOT NULL DEFAULT '',
    last_seen_at      DATETIME     NULL,
    log_level         VARCHAR(16)  NOT NULL DEFAULT 'info',
    update_version    VARCHAR(64)  NOT NULL DEFAULT '',
    update_id         BIGINT       NOT NULL DEFAULT 0,
    update_error      VARCHAR(500) NOT NULL DEFAULT '',
    node_errors       JSON         NULL,
    sort              INT          NOT NULL DEFAULT 0,
    remark            VARCHAR(255) NOT NULL DEFAULT '',
    created_at        DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at        DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    UNIQUE KEY uk_node_machine_name (name),
    UNIQUE KEY uk_node_machine_token (token_hash),
    UNIQUE KEY uk_node_machine_enroll (enroll_hash)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4;

-- 一行表示该 server 可以由 v2node 运行。machine_id 为空时使用节点 token，
-- 非空时该节点归节点机管理，只能用节点机凭据访问。
CREATE TABLE v2node_node (
    server_id              BIGINT        NOT NULL PRIMARY KEY,
    machine_id             BIGINT        NULL,
    listen_ip              VARCHAR(255)  NOT NULL DEFAULT '',
    trusted_x_forwarded_for JSON         NULL,
    cert_mode              VARCHAR(16)   NOT NULL DEFAULT '',
    cert_file              VARCHAR(500)  NOT NULL DEFAULT '',
    key_file               VARCHAR(500)  NOT NULL DEFAULT '',
    provider               VARCHAR(64)   NOT NULL DEFAULT '',
    dns_env                VARCHAR(1000) NOT NULL DEFAULT '',
    tls_cert               LONGTEXT      NULL,
    tls_key                LONGTEXT      NULL,
    reject_unknown_sni     BOOLEAN       NOT NULL DEFAULT FALSE,
    mtu                    SMALLINT UNSIGNED NOT NULL DEFAULT 0,
    server_port_range      VARCHAR(32)   NOT NULL DEFAULT '',
    user_hint_is_mandatory BOOLEAN       NOT NULL DEFAULT FALSE,
    audit_enable           BOOLEAN       NOT NULL DEFAULT FALSE,
    sort                   INT           NOT NULL DEFAULT 0,
    created_at             DATETIME      NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at             DATETIME      NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    KEY idx_v2node_node_machine (machine_id),
    CONSTRAINT fk_v2node_node_server FOREIGN KEY (server_id) REFERENCES server (id) ON DELETE CASCADE,
    CONSTRAINT fk_v2node_node_machine FOREIGN KEY (machine_id) REFERENCES node_machine (id) ON DELETE SET NULL
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4;

-- +goose Down
DROP TABLE v2node_node;
DROP TABLE node_machine;
