# GoBoard

English | [简体中文](README.zh-CN.md) | [繁體中文](README.zh-TW.md) | [العربية](README.ar.md)

A management panel for proxy services. Users buy plans and get their subscriptions; administrators manage users, orders and nodes. Nodes run [GoBoardNode](https://github.com/vaxilu/GoBoardNode), [soga](https://github.com/vaxilu/soga), or a gvboard-compatible v2node build. See [docs/v2node.md](docs/v2node.md) for the v2node node and machine APIs and [docs/device-risk.md](docs/device-risk.md) for device, risk and order-origin behavior. The features are modeled on [Xboard](https://github.com/cedar2025/Xboard) and re-implemented in Go and React.

## Features

- **Three sites**: user site, randomly-pathed admin site (optionally a separate domain), and a separate `/staff` staff site. Staff only see clients whose `inviter_id` is their own account; admins and other staff are excluded by construction
- **Protocols**: VMess, VLESS, Trojan, Shadowsocks, Hysteria 2, AnyTLS, Mieru and SOCKS5, with REALITY, child nodes, time-based traffic rates and route rules
- **11 subscription formats**: share links, Clash Meta, Clash, Stash, sing-box, Shadowrocket, Quantumult X, Loon, Surge, Surfboard and SIP008, with editable templates
- **Sales**: plans, orders, coupons, gift cards, referral commissions and withdrawals
- **Payments**: EPay, Alipay face-to-face, BTCPay, CoinPayments and MGate
- **Support**: tickets, notices, a knowledge base, email reminders and a Telegram bot
- **Devices and risk**: per-user device limits with eight warning nodes, MySQL-session revocation, concurrent-safe device quota, IP/CIDR blacklist, bounded-memory auto-ban and offline IP geolocation. Device limits are enforced by the panel by default; nodes can still receive the plan limit when the setting is turned off
- **Subscription guard**: merge external Clash YAML subscriptions by plan/group/user, prefix/filter and cache full node lists, plus node UA whitelist rules applied after merge to internal and external nodes. Fetches reject private/reserved addresses and redirects (SSRF); the cache is bounded in memory with no Redis
- **v2node machines**: admin UI for machine enrollment, revoke/re-enroll, teardown and sort; per-node v2node settings, machine assignment and node token copy
- **Operations**: one-click GitHub installer with update rollback points (binary + web + database), automatic 03:30 backups with configurable retention and S3/MinIO upload, manual backup, guarded restore/import, MySQL/RabbitMQ/proxy/SSL update checks and a systemd service menu
- **Interface**: works on phones and has a dark mode. The user site is available in English, Simplified Chinese, Traditional Chinese, Japanese, Korean, Vietnamese, Russian and Persian; the admin and staff sites in English, Simplified Chinese and Russian (the admin pages added in this port use Chinese source strings with English/Russian coverage for the new guard/risk/machine controls; older untranslated admin strings fall back to Chinese)

## Requirements

- Linux with systemd, amd64 or arm64
- MySQL 8.0.19 or later, plus the MySQL 8 `mysqldump` and `mysql` clients for backups/restores
- nginx or another reverse proxy that provides HTTPS
- One or more servers running GoBoardNode or soga, or a gvboard-compatible v2node/v2node machine node
- systemd; a TTY for interactive installs (non-interactive fresh installs can pass flags/environment variables)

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
Certbot/acme.sh when SSL is configured. The installer uses `/dev/tty` for all prompts,
never the piped script stdin; without a TTY it requires the corresponding flags or
`GOBOARD_DB_*`/`GOBOARD_ADMIN_EMAIL` environment variables. The generated administrator
password is shown once.

The installer creates the schema and first administrator, verifies the Release SHA-256
from `checksums.txt`, installs the binary, user/admin/staff web bundles, systemd unit and
config, then starts the service. If Nginx or Caddy is already installed, it writes and
validates a dedicated reverse-proxy site for the domain and can obtain TLS with
Certbot/acme.sh. Installed systems open a 10-item systemd menu covering update, rollback,
backup, restore/import, MySQL, RabbitMQ, Nginx/Caddy/SSL/OS updates, service control,
connection information and S3/automatic-backup settings. Updates create a rollback point
(binary + web + `.env` + database), require the Release SHA-256 and automatically restore
the previous version if the health check fails.

The installer stores the database backup directory at `/usr/local/goboard/backups` by
default. Automatic backups run daily at 03:30, keep 7 local copies, and can upload to any
S3-compatible endpoint. All administrator-facing backups are in the admin Backup page;
the CLI equivalents are:

```bash
goboard backup
goboard backup-settings --time 03:30 --keep 7
goboard restore --file /usr/local/goboard/backups/goboard-....sql.gz --yes   # stop the service first
```

## Documentation

- [docs/v2node.md](docs/v2node.md) — v2node/machine protocol and admin operations
- [docs/device-risk.md](docs/device-risk.md) — device quota, blacklist, auto-ban, login scan and activity
- [docs/staff-and-guard.md](docs/staff-and-guard.md) — staff access model, external Clash merge and UA rules
- [docs/operations.md](docs/operations.md) — installer menu, updates, rollback, backups and restores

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
