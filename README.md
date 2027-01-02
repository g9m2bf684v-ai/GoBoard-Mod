# GoBoard

English | [简体中文](README.zh-CN.md) | [繁體中文](README.zh-TW.md) | [العربية](README.ar.md)

A management panel for proxy services. Users buy plans and get their subscriptions; administrators manage users, orders and nodes. Nodes run [GoBoardNode](https://github.com/vaxilu/GoBoardNode), [soga](https://github.com/vaxilu/soga), or a gvboard-compatible v2node build. See [docs/v2node.md](docs/v2node.md) for the v2node node and machine APIs and [docs/device-risk.md](docs/device-risk.md) for device, risk and order-origin behavior. The features are modeled on [Xboard](https://github.com/cedar2025/Xboard) and re-implemented in Go and React.

## Features

- **Three sites**: user site, randomly-pathed admin site (optionally a separate domain), and a staff site under each dealer's configured `staff_path` (`/staff` default only when no dealer sub-site exists). Staff only see clients whose `inviter_id` is their own account; admins and other staff are excluded by construction
- **Protocols**: VMess, VLESS, Trojan, Shadowsocks, Hysteria 2, AnyTLS, Mieru and SOCKS5, with REALITY, child nodes, time-based traffic rates and route rules
- **11 subscription formats**: share links, Clash Meta, Clash, Stash, sing-box, Shadowrocket, Quantumult X, Loon, Surge, Surfboard and SIP008, with editable templates
- **Sales**: plans, orders, coupons, gift cards, referral commissions and withdrawals
- **Payments**: EPay, Alipay face-to-face, BTCPay, CoinPayments and MGate
- **Support**: tickets, notices, a knowledge base, email reminders and a Telegram bot
- **Devices and risk**: per-user device limits with eight warning nodes, MySQL-session revocation, concurrent-safe device quota, IP/CIDR blacklist, bounded-memory auto-ban and offline IP geolocation. Device limits are enforced by the panel by default; nodes can still receive the plan limit when the setting is turned off
- **Subscription guard**: merge external Clash YAML subscriptions by plan/group/user, prefix/filter and cache full node lists, plus node UA whitelist rules applied after merge to internal and external nodes. Fetches reject private/reserved addresses and redirects (SSRF); the cache is bounded in memory with no Redis
- **v2node machines**: admin UI for machine enrollment, revoke/re-enroll, teardown and sort; per-node v2node settings, machine assignment and node token copy
- **Compatibility & migration**: optional V2Board/V3Board `/api/v1` compatibility routes (including XiaoV2Board/Nextin iOS response/state semantics) and legacy subscription/payment/Telegram paths; `goboard import` migrates V2Board/V3Board/Xboard from a verified `panel-to-goboard-backup` bundle, SQL dump, live DB or Redis, imports old App sessions into the `session` table so users stay logged in after the old Redis is retired, converts settings and basic external nodes, and supports `--dry-run`, duplicate-email policy and post-import counts. Compat flags can be toggled in `config.yaml` or with `GOBOARD_COMPAT_*` in `goboard.env`; Redis is only an optional fallback before sessions are imported
- **Operations**: one-click GitHub installer with blank-VPS bootstrap (MySQL 8, optional RabbitMQ, Caddy/Nginx + HTTPS), update rollback points (binary + web + database), schedule-configurable automatic backups (hourly, daily, weekly or custom cron) with configurable retention and S3/MinIO upload, manual backup, guarded restore/import, MySQL/RabbitMQ/proxy/SSL update checks and a systemd service menu
- **Interface**: works on phones and has a dark mode. The user site is available in English, Simplified Chinese, Traditional Chinese, Japanese, Korean, Vietnamese, Russian and Persian; the admin and staff sites in English, Simplified Chinese and Russian (the admin pages added in this port use Chinese source strings with English/Russian coverage for the new guard/risk/machine controls; older untranslated admin strings fall back to Chinese)

## Requirements

- Ubuntu/Debian Linux with systemd, amd64 or arm64, root access and outbound network
- MySQL 8.0.19 or later, plus the MySQL 8 `mysqldump` and `mysql` clients. The one-click installer can install and configure MySQL 8.0 on a blank Ubuntu/Debian VPS; MariaDB is detected and rejected without overwriting data.
- RabbitMQ is optional in the code (`GOBOARD_AMQP_URL`): when configured, traffic reports go through a durable queue before batch database writes. The installer installs and configures RabbitMQ by default; `--no-rabbitmq` disables it and uses direct database writes. Redis is not required; it is used read-only only when `compat.legacy_sessions` is enabled and `compat.legacy_session_prefixes` is configured as a fallback. Imported sessions are stored in MySQL.
- A reverse proxy with HTTPS. The installer uses an existing Nginx/Caddy, or installs Caddy by default; Nginx + Certbot is used when Nginx is selected/available.
- One or more servers running GoBoardNode or soga, or a gvboard-compatible v2node/v2node machine node
- A TTY for interactive installs; fully non-interactive fresh installs use `--domain` and `--email`

## Installation

Public repository, one-click install:

```bash
curl -fsSL https://raw.githubusercontent.com/g9m2bf684v-ai/GoBoard-Mod/main/install.sh \
  | sudo bash -s -- --domain panel.example.com --email admin@example.com
```

Private repository (the current state of this repository), using `GITHUB_TOKEN`:

```bash
TOKEN="github_pat_..."
curl -fsSL \
  -H "Authorization: Bearer $TOKEN" \
  -H "Accept: application/vnd.github.raw" \
  "https://api.github.com/repos/g9m2bf684v-ai/GoBoard-Mod/contents/install.sh?ref=main" \
  | sudo GITHUB_TOKEN="$TOKEN" bash -s -- \
      --domain panel.example.com --email admin@example.com \
      --repo g9m2bf684v-ai/GoBoard-Mod
```

`raw.githubusercontent.com` does not authenticate private repositories. The token is only
used for the script and Release asset downloads; it is never written to the config or
database. A fine-grained token needs repository contents read permission.

For a public repository the Release asset is also directly installable:

```bash
curl -fsSL https://github.com/g9m2bf684v-ai/GoBoard-Mod/releases/latest/download/install.sh \
  | sudo bash -s -- --domain panel.example.com --email admin@example.com
```

The default repository is `g9m2bf684v-ai/GoBoard-Mod`; override it with `--repo` or
`GOBOARD_REPO`. `--version <tag>` selects a specific Release, and `--port` changes the
panel listen port (default 8080). `--domain` is mandatory for automatic fresh installs,
and is validated as a hostname. `--email` is the administrator email and is used by
Caddy/Certbot when SSL is configured. The installer uses `/dev/tty` for all prompts,
never the piped script stdin. With `--domain` and `--email` it can run without a TTY and
uses the local MySQL auto-provisioning defaults; an external MySQL additionally needs
`GOBOARD_DB_*` (or `--db-*` flags). The generated administrator, MySQL and RabbitMQ
passwords are shown once.

On a blank Ubuntu/Debian VPS the `--domain` + `--email` command performs the whole
stack bootstrap: installs base packages, MySQL 8.0 (from the distribution or the official
MySQL APT repository when the distribution would use MariaDB), creates the `goboard`
database and a dedicated strong random user, installs RabbitMQ and creates a dedicated
vhost/user, installs Caddy (or Nginx + Certbot), opens UFW 80/443 when UFW is active, then
verifies the Release SHA-256 from `checksums.txt`, installs the binary, user/admin/staff web
bundles, systemd unit and config, starts the service, runs migrations and prints the
one-time database/RabbitMQ/admin credentials. MySQL `--db-host`, `--db-user` and related
flags select an external database instead; local MySQL provisioning is skipped in that
case. `--no-rabbitmq` leaves `GOBOARD_AMQP_URL` empty.

MariaDB is detected and the install stops safely; an existing MySQL 8.0.19+ server and
database are reused without dropping data. When Nginx or Caddy is already installed, that
proxy is used; otherwise Caddy is installed by default. The generated
`/etc/goboard/goboard.env` contains `GOBOARD_DSN` and (when RabbitMQ is enabled)
`GOBOARD_AMQP_URL`. Installed systems open an 11-item systemd menu (plus `0) 退出`)
covering update, rollback, backup, restore/import, MySQL, RabbitMQ, Nginx/Caddy/SSL/OS
updates, service control, connection information, proxy-core management, and Staff /
reverse-proxy domain authorization (with backup + validation + automatic restore).
Updates create a rollback
point (binary + web + `.env` + database), require the Release SHA-256 and automatically
restore the previous version if the health check fails.

The installer stores the database backup directory at `/usr/local/goboard/backups` by
default. Automatic backups default to daily at 03:30, keep 7 local copies, and can run
every 1/3/6/12 hours, on a chosen weekday, or from a custom 5-field cron expression.
They can upload to any S3-compatible endpoint. All administrator-facing backups are in
the admin Backup page; the CLI equivalents are:

```bash
goboard backup
goboard backup-settings --time 03:30 --keep 7
goboard backup-settings --schedule hours --interval-hours 3 --keep 14
goboard backup-settings --schedule weekly --weekday 1 --time 04:00
goboard backup-settings --schedule cron --cron "0 4 * * *"
goboard restore --file /usr/local/goboard/backups/goboard-....sql.gz --yes   # stop the service first
```

Migration backups can be produced on the old VPS with the separate
`panel-to-goboard-backup` tool and imported on the new VPS through menu
`4) 数据库导入/恢复` (option `2` for a bundle). The import verifies `SHA256SUMS`,
loads SQL into a temporary `goboard_import_*` database (the installer grants this
privilege), backs up the target, stops the service, and migrates old login sessions
into MySQL so the old Redis can be shut down after the App is verified.

## Documentation

- [docs/v2node.md](docs/v2node.md) — v2node/machine protocol and admin operations
- [docs/device-risk.md](docs/device-risk.md) — device quota, blacklist, auto-ban, login scan and activity
- [docs/staff-and-guard.md](docs/staff-and-guard.md) — staff access model, external Clash merge and UA rules
- [docs/operations.md](docs/operations.md) — installer menu, updates, rollback, backups and restores
- [docs/compat.md](docs/compat.md) — V2Board/V3Board compatibility switches and legacy sessions
- [docs/migrate-v3board.md](docs/migrate-v3board.md) — bundle/direct migration of V2Board, V3Board and Xboard, including Redis-free App sessions
- [docs/xiaov2board-api.md](docs/xiaov2board-api.md) — XiaoV2Board/Nextin iOS API compatibility, response mapping and curl checks
- [docs/importer-v2board-v3board-xboard.md](docs/importer-v2board-v3board-xboard.md) — technical importer summary and porting handoff for V2Board/V3Board/Xboard
- [docs/ez-goboard-theme.md](docs/ez-goboard-theme.md) — EZ-GoBoard 用户端主题、主题切换与 Nextin 一键登录配置

For the original GoBoard documentation, see <https://www.yougotme.cc/en/goboard/>.

## Building from source

You need Go 1.27.5 or later, Node.js 22.22 or later and pnpm 11.

```bash
git clone https://github.com/vaxilu/GoBoard.git
cd GoBoard/front
pnpm install --frozen-lockfile
pnpm build
cd ../backend
CGO_ENABLED=0 go build -trimpath -o ../goboard ./cmd/goboard
cd ..
mkdir -p web
cp -r front/apps/user/dist web/user
cp -r front/apps/admin/dist web/admin
cp -r front/apps/staff/dist web/staff
```

The staff UI is built as `@goboard/staff`. It is optional at startup for older web directories, but releases built here include it. Set `GOBOARD_WEB_DIR` to the absolute path of the `web` directory when you run the program. The MySQL client used by restores is `GOBOARD_MYSQL` (default `mysql`); backups use `GOBOARD_MYSQLDUMP` (default `mysqldump`).

## License

[MIT](LICENSE).
