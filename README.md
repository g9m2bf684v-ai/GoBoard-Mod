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
- **Operations**: one-click GitHub installer with update rollback points (binary + database), automatic 03:30 backups with configurable retention and S3/MinIO upload, manual backup, guarded restore/import and a systemd service menu
- **Interface**: works on phones and has a dark mode. The user site is available in English, Simplified Chinese, Traditional Chinese, Japanese, Korean, Vietnamese, Russian and Persian; the admin and staff sites in English, Simplified Chinese and Russian (the admin pages added in this port use Chinese source strings with English/Russian coverage for the new guard/risk/machine controls; older untranslated admin strings fall back to Chinese)

## Requirements

- Linux with systemd, amd64 or arm64
- MySQL 8.0.19 or later, plus the MySQL 8 `mysqldump` and `mysql` clients for backups/restores
- nginx or another reverse proxy that provides HTTPS
- One or more servers running GoBoardNode or soga, or a gvboard-compatible v2node/v2node machine node
- A terminal and systemd for the installer

## Installation

One-click install or open the operations menu:

```bash
sudo bash <(curl -fsSL https://github.com/OWNER/REPO/releases/latest/download/install.sh)
```

The release asset has `REPO` filled with the repository that published it. If you run the repository copy directly, set `GOBOARD_REPO=OWNER/REPO` or edit the `REPO` line. Fresh installs are interactive and create the admin password once. Installed systems open a menu with update/rollback, backup, restore, import, service control, logs and S3 settings.

The installer stores the database backup directory at `/usr/local/goboard/backups` by default. Automatic backups run daily at 03:30, keep 7 local copies, and can upload to any S3-compatible endpoint. All administrator-facing backups are in the admin Backup page; the CLI equivalents are:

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
