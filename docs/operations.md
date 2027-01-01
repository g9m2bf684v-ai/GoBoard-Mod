# Installation and operations

`install.sh` is both a one-click installer and a systemd operations menu. It installs
the `goboard` service under `/usr/local/goboard`, writes `/etc/goboard/goboard.env`,
keeps backups under `/usr/local/goboard/backups` (configurable), and installs the menu
wrapper as `/usr/local/bin/goboard`. The backend binary is
`/usr/local/goboard/goboard`; the wrapper in `/usr/local/bin/goboard` is what the
documented `goboard backup`, `goboard restore`, and other shortcuts invoke.

## Requirements

- Ubuntu/Debian Linux with systemd, root access, and outbound network.
- MySQL **8.0.19 or newer** (MariaDB is not supported). On a blank Ubuntu/Debian VPS the
  installer installs MySQL 8.0 from the distribution packages or the official MySQL APT
  repository, starts it, and creates the database/user. An existing MySQL 8.0.19+ server
  and database are reused without dropping data.
- RabbitMQ is **optional in the current code** through `GOBOARD_AMQP_URL` (see
  "Runtime dependencies checked from source" below). The installer installs and
  configures RabbitMQ by default; `--no-rabbitmq` skips it and leaves the URL empty, so
  traffic writes directly to MySQL. Redis is not used and is not installed.
- A reverse proxy with HTTPS. The installer uses an existing Nginx/Caddy or installs Caddy
  by default; Nginx + Certbot is used when Nginx is selected/available.
- `curl`; also `sha256sum` (or `shasum`), `flock`, `tar`, `gzip`, and `systemctl`. The
  installer installs base utilities (`curl`, `jq`, `gzip`, `tar`, `openssl`,
  `ca-certificates`, `cron`, `gnupg`, `util-linux`) and `mysql-client` as needed.
- A TTY for interactive installs. Piped installation is safe: the installer never reads
  prompts from the script's stdin; every prompt uses `/dev/tty`. With `--domain` and
  `--email`, a blank VPS install can run without a TTY using local MySQL defaults.

## Automated stack bootstrap

On a blank Ubuntu/Debian VPS, `--domain` + `--email` performs the complete stack
bootstrap before installing the GoBoard binary:

1. Install base tools (`curl`, `jq`, `gzip`, `tar`, `openssl`, `ca-certificates`, `cron`,
   `gnupg`, `util-linux`).
2. Detect MariaDB and stop safely if found; install MySQL 8.0 if missing (distribution
   package or official MySQL APT repository if the distribution defaults to MariaDB),
   enable the service, and create the `goboard` database plus a dedicated user with a
   generated strong password.
3. Install RabbitMQ by default, create a dedicated vhost (`goboard`) and user with a
   generated password, and set permissions. If `GOBOARD_AMQP_URL` is supplied in the
   default `auto` mode, the local RabbitMQ installation is skipped. `--rabbitmq` forces a
   local install (clearing an inherited URL); `--no-rabbitmq` opts out entirely.
4. Install Caddy by default when no proxy exists, or use an existing Nginx/Caddy. Nginx
   mode installs Certbot; Caddy obtains/renews certificates automatically.
5. If `ufw` is active, add `80/tcp` and `443/tcp` and leave SSH rules untouched.
6. Download and verify the Release, create the schema/admin, start `goboard`, validate the
   proxy configuration, and print the DB, RabbitMQ, and admin credentials once.

The credentials are written to `/etc/goboard/goboard.env` as `GOBOARD_DSN` and
`GOBOARD_AMQP_URL`. A generated MySQL password looks like `A!<hex>` (strong, no quote or
DSN-delimiter characters); RabbitMQ uses a separate generated value. The admin password
is printed only once.

If the target is an external MySQL, use `--db-host`/`--db-*` or `GOBOARD_DB_*`. The installer
does not install/provision MySQL locally in that case; it installs `mysql-client` and
validates the external version and connection. If `/etc/goboard/goboard.env` already
exists, the one-click flow opens the installed menu instead of rerunning provisioning;
`GOBOARD_JWT_SECRET`, the existing database, and existing RabbitMQ accounts are preserved.
A rerun with a partial local database keeps the data; if the `goboard` user already exists
and no password was supplied, the installer creates a suffixed account instead of resetting
the old password.

## One-click install

### Public repository

```bash
curl -fsSL https://raw.githubusercontent.com/g9m2bf684v-ai/GoBoard-Mod/main/install.sh \
  | sudo bash -s -- --domain panel.example.com --email admin@example.com
```

The release asset works too:

```bash
curl -fsSL https://github.com/g9m2bf684v-ai/GoBoard-Mod/releases/latest/download/install.sh \
  | sudo bash -s -- --domain panel.example.com --email admin@example.com
```

### Private repository (the current state of this repository)

`raw.githubusercontent.com` does not authenticate private content. Fetch `install.sh`
through the GitHub Contents API, with a token that can read repository contents, and
pass that token to the installer so it can also download the private Release assets:

```bash
TOKEN='github_pat_...'
curl -fsSL \
  -H "Authorization: Bearer $TOKEN" \
  -H "Accept: application/vnd.github.raw" \
  "https://api.github.com/repos/g9m2bf684v-ai/GoBoard-Mod/contents/install.sh?ref=main" \
  | sudo bash -s -- \
      --domain panel.example.com --email admin@example.com \
      --repo g9m2bf684v-ai/GoBoard-Mod --token "$TOKEN"
```

Prefer `GITHUB_TOKEN` over `--token` if process arguments are visible; the installer
never writes the token to the config, release log, or database. `--token` and
`GITHUB_TOKEN` both support private Release assets. A token needs at least
`contents:read` permissions (the Contents API/releases endpoints are read-only here).

`--domain` is mandatory for an automatic fresh install and is validated as a hostname.
With `--domain` + `--email`, the installer does not need to prompt for local MySQL: it
auto-provisions the local stack. In an interactive run without `--domain`, it asks for
the domain, admin email, and (for a non-default external database) the MySQL prompts on
`/dev/tty`. For an external database in a non-interactive run, set `GOBOARD_DB_HOST`,
`GOBOARD_DB_PORT`, `GOBOARD_DB_NAME`, `GOBOARD_DB_USER`, `GOBOARD_DB_PASSWORD` (or the
corresponding `--db-*` flags) and `GOBOARD_DB_USER`/`GOBOARD_DB_PASSWORD`. `--email` is the
administrator email; without it and without a TTY the install stops with a clear error.

If Nginx or Caddy is already installed, a fresh install uses it; otherwise it installs
Caddy by default (falling back to Nginx when Caddy is not available). It writes a
dedicated reverse-proxy site, validates it (`nginx -t` or `caddy validate`), and reloads
or starts it. With `--email` it configures Certbot for Nginx or TLS email for Caddy. The
DNS record must already point at the server for certificate issuance to succeed; Caddy
retries automatically after DNS/firewall fixes.

The installer downloads the architecture-specific release, verifies the SHA-256 value
from `checksums.txt`, provisions the stack, creates the schema and first administrator,
installs the binary, user/admin/staff web bundles, systemd unit and config, starts the
service, and waits up to 30 seconds for `/api/v1/user/config`. The generated DB, RabbitMQ,
and administrator credentials are printed once.

## Flags and environment

```text
--domain <host>          panel hostname; required for automatic fresh installs
--port <port>            fresh-install listen port, default 8080; on update, changes GOBOARD_LISTEN
--email <email>          administrator email; also used for Caddy/Certbot TLS
--repo <owner/repo>      default g9m2bf684v-ai/GoBoard-Mod, or GOBOARD_REPO
--token <pat>            GitHub token for private repositories, or GITHUB_TOKEN
--version <tag>          release tag; default latest (also GOBOARD_VERSION)
--db-host <host>         MySQL host; empty/127.0.0.1/localhost enables local auto-provisioning
--db-port <port>         MySQL port, default 3306
--db-name <name>         database name, default goboard
--db-user <user>         MySQL user, default goboard; an existing user is preserved and a suffixed user is created
--db-password <pass>     use this MySQL password; otherwise local provisioning generates one
--mysql-root-password <pw> local MySQL root password (default: auth_socket/debian.cnf)
--rabbitmq               force install/configure local RabbitMQ (default)
--no-rabbitmq            skip RabbitMQ; GOBOARD_AMQP_URL stays empty and traffic writes directly to MySQL
--proxy <mode>           auto / caddy / nginx / none
-h, --help               usage
```

`GOBOARD_REPO`, `GOBOARD_VERSION`, `GOBOARD_DOMAIN`, `GOBOARD_ADMIN_EMAIL`,
`GOBOARD_DB_HOST/PORT/NAME/USER/PASSWORD`, `MYSQL_ROOT_PASSWORD`, `MYSQL_ROOT_USER`,
`GOBOARD_AMQP_URL`, `GOBOARD_JWT_SECRET`, and `GOBOARD_RABBITMQ_USER` are read from the
environment. `--db-password`, `--mysql-root-password`, and `--token` appear in process
arguments; prefer environment variables or interactive input on a shared host. Do not
commit shell history containing these values.

The whole command is guarded by `flock` (`/var/lock/goboard-installer.lock`); a second
installer or `goboard` menu process refuses to run concurrently. Read-only `status`,
`logs`, and `admin-path` do not take the lock. The menu holds the lock for its lifetime.

## Menu and shortcuts

```text
sudo bash install.sh                 # fresh install, or the menu when installed
sudo bash install.sh menu            # same menu
sudo bash install.sh install         # fresh install; refuses if already installed
sudo bash install.sh update          # latest release or --version tag
sudo bash install.sh rollback        # interactive rollback; no TTY: latest point incl. DB
sudo bash install.sh backup          # manual DB backup
sudo bash install.sh import [file]   # SQL restore, or the data menu without a file
sudo bash install.sh restore [file]  # SQL restore, or the data menu without a file
sudo bash install.sh import-xboard   # Xboard/v2board importer
sudo bash install.sh backup-settings --show
sudo bash install.sh status
sudo bash install.sh logs [follow]
sudo bash install.sh start|stop|restart
sudo bash install.sh admin-path
sudo bash install.sh menu
```

The menu has eleven top-level entries:

1. Update GoBoard-Mod to latest or a specific release.
2. Rollback: choose a rollback point, then binary+web only (keeps current DB) or
   binary+web+DB snapshot (red warning). The default is the newest point.
3. Backup submenu: immediate manual backup, automatic-backup settings (time, retention,
   S3/MinIO, `.json` records), and backup listing.
4. Import/restore: internal SQL backup list, a verified `.tar.gz` bundle from
   `panel-to-goboard-backup`, loose `.sql`/`.sql.gz` plus optional
   `settings.json`/`sessions.json`, arbitrary absolute SQL restore, or the direct
   Xboard/V2Board/V3Board DSN importer. Bundle and loose-file paths run a
   read-only `--dry-run` before the mandatory backup/stop/import/start sequence.
5. Update MySQL 8.0: shows current and apt/dnf candidate, blocks MariaDB and non-8.0
   major versions, requires a full DB backup, upgrades packages while preserving
   `my.cnf`/data, restarts MySQL, then restarts and health-checks GoBoard-Mod.
6. Update RabbitMQ only when it is installed. If absent, it reports that the current code
   supports the optional RabbitMQ traffic queue through `GOBOARD_AMQP_URL`, that traffic is
   currently written directly to MySQL, and that RabbitMQ can be enabled by installing
   `rabbitmq-server` and rerunning with `--rabbitmq`.
7. Other system components: All-in-one Check, Nginx, Caddy, Certbot/acme.sh, certificate
   renewal (dry-run or real), essential OS packages, security updates, installer-script
   update, and domain/proxy reconfiguration. Installer-script changes are syntax-checked
   with `bash -n` before replacing `/usr/local/bin/goboard`.
8. Service control: start, stop, restart, status, live `journalctl -f` logs, and the
   component version table.
9. Connection information and paths. No DB password or JWT secret is printed; open
   `/etc/goboard/goboard.env` yourself if you need those values.
10. Install or update the proxy cores (`mihomo` / `sing-box`).
11. Staff / reverse-proxy domain authorization:
    - add/authorize a Staff domain (Caddy or Nginx block + automatic TLS; Nginx uses
      Certbot);
    - add a reverse-proxy domain or a trusted-proxy IP/CIDR (`GOBOARD_TRUSTED_PROXIES`);
    - list/remove authorized domains and reload Caddy/Nginx;
    - every edit is backed up and validated before reload, and the installer restores the
      backup when validation fails.
0. Exit (the old `11) 退出` entry moved to `0) 退出`).

Dangerous menu actions require `[y/N]` confirmation. Each menu selection is guarded by
the installer lock; `systemctl is-active` and the local health endpoint are checked after
starts and updates.

### Staff / reverse-proxy domains (menu 11)

Menu `11) 域名授权 / 反向代理（Staff / Reverse Proxy）` writes a managed site block for a
Staff or reverse-proxy subdomain. Caddy uses a `# BEGIN GOBOARD_STAFF_DOMAIN <domain>`
(or `GOBOARD_REVERSE_PROXY_DOMAIN`) marker block and automatic TLS; Nginx writes a
per-domain file under `conf.d` or `sites-available` and runs Certbot when available.
Every change first copies the target config to `*.bak.<timestamp>`, validates it with
`caddy validate` / `nginx -t`, and restores the backup on failure before reloading. The
authorized list is stored in `/etc/goboard/authorized-domains.tsv`; the main domain is
rejected so it cannot be overwritten. Trusted reverse-proxy IPs/CIDRs are stored in
`GOBOARD_TRUSTED_PROXIES` in `/etc/goboard/goboard.env` and the service is restarted after
the change. Re-running a failed change is safe because the original config is restored.

## Runtime dependencies checked from source

- MySQL is required: `backend/internal/config/config.go` parses `GOBOARD_DSN` and
  `backend/go.mod` depends on `github.com/go-sql-driver/mysql`.
- RabbitMQ is **not removed**; it is an optional traffic queue:
  - `backend/go.mod` includes `github.com/rabbitmq/amqp091-go`;
  - `backend/internal/config/config.go` loads `GOBOARD_AMQP_URL` and validates it with
    `amqp.ParseURI`; an empty value means direct database writes;
  - `backend/internal/queue/queue.go` implements the durable/quorum queue;
  - `backend/cmd/goboard/main.go` calls `TrafficQueue.Configure(cfg.AMQPURL, "goboard.traffic")`;
  - `backend/.env.example` documents `GOBOARD_AMQP_URL`.
  It is optional, so `--no-rabbitmq` is a legitimate low-RAM mode.
- Redis is not used; only comments mention that Redis is intentionally avoided. The
  installer does not install Redis.
- MinIO appears only as `minio-go` client code for S3-compatible backup upload; no MinIO
  server is required. The application has an internal scheduler, so `cron` is installed as
  a base utility but is not a runtime dependency.

The MySQL/RabbitMQ environment variables written by the installer are exactly:

```text
GOBOARD_DSN='<user>:<password>@tcp(<host>:<port>)/<database>?charset=utf8mb4&parseTime=true'
GOBOARD_AMQP_URL='amqp://<user>:<password>@127.0.0.1:5672/<vhost>'
```

`GOBOARD_AMQP_URL` is written as an empty single-quoted value when RabbitMQ is disabled.
`GOBOARD_JWT_SECRET` is generated or preserved, and `GOBOARD_LISTEN`, `GOBOARD_WEB_DIR`,
`GOBOARD_BACKUP_DIR`, `GOBOARD_MYSQLDUMP`, `GOBOARD_MYSQL`, `GOBOARD_DOMAIN`, and
`GOBOARD_TRUSTED_PROXIES` are also managed in the same file. The optional
`GOBOARD_DEVICE_IDLE_TTL`, `GOBOARD_PROXY_BRIDGE_MAX_PROCS`, and
`GOBOARD_PROXY_BRIDGE_IDLE_TTL` values override their defaults when set.

## Updates and rollback

`update` resolves the latest Release (or `--version` tag) through the GitHub API. For a
private repository use `--token` or `GITHUB_TOKEN`; 401/403/404 responses explain that
the repo may be private, that the token/permissions may be missing, or that the Release
tag has not been created. The SHA-256 of the downloaded tarball must match
`checksums.txt`. The installer does not silently accept a missing checksum.

A rollback point contains the current binary, current user/admin/staff web directory,
current service unit and environment file, and a database snapshot. Points are retained
(last five by default) under `/usr/local/goboard/.rollback`. During an update the service
is stopped, the new release is installed, migrations run when the new binary starts, and
the health check waits up to 30 seconds. On failure the installer automatically restores
the old binary/web and DB snapshot, starts the old version, and prints the last 30
`journalctl` lines if it cannot recover.

Manual rollback from the menu offers binary+web only (safe: new orders, traffic and
sessions are not rolled back) or binary+web+DB. The latter is a red-warning action that
replaces the current database. Rollback requires `systemctl is-active` after restart.

## Automatic and manual backup

Automatic backups default to daily at 03:30 with retention 7, using the same
gzip-compressed SQL plus same-name `.json` sidecar (`goboard-....sql.gz.json`) and
optional S3/MinIO upload. The schedule can be every 1/3/6/12 hours, daily at any
`HH:MM`, weekly on a chosen weekday and time, or a custom 5-field cron expression;
invalid cron expressions are rejected before saving. Settings are stored by the
backend and exposed through `goboard backup-settings` and the menu. Changes saved in
the admin settings page take effect on the next scheduler tick without a restart;
changes made from the installer menu restart the service automatically.

Manual backup intentionally uses `mysqldump --single-transaction --routines --triggers`.
The installer runs the normal backend backup command through a temporary `mysqldump`
wrapper that adds those options, so the backend still writes the `.sql.gz` file, the
`.json` record, and (when configured) the S3 upload. The installer then verifies
`gzip -t`, rejects zero-byte files, and prints the path and size.

```bash
goboard backup
goboard backup-settings --show
goboard backup-settings --time 04:00 --keep 14
goboard backup-settings --schedule hours --interval-hours 3 --keep 14
goboard backup-settings --schedule weekly --weekday 1 --time 04:00
goboard backup-settings --schedule cron --cron "0 4 * * *"
goboard backup-settings --upload-enabled --endpoint https://s3.example.com \
  --region us-east-1 --bucket goboard --prefix backups \
  --access-key AKIA... --secret-key-stdin
```

The menu reads the S3 secret without echo. Changes made through the menu restart the
service automatically. `goboard` here is the installed wrapper; the backend binary is
`/usr/local/goboard/goboard`. The wrapper runs backend commands as the `goboard` service
user.

## Restore and import

The menu and `restore`/`import` paths validate that the file exists, is non-empty, has a
`.sql` or `.sql.gz` suffix, and passes `gzip -t` for compressed files. A mandatory
pre-import backup is created before stopping the service. The installer then restores the
database, starts the service (which runs the idempotent schema migrations), and checks
health. On failure it prints the exact `systemctl stop` / `goboard restore --file ...`
/ `systemctl start` recovery commands with the pre-import backup path.

`goboard restore` normally refuses to run while the service is active and creates its own
pre-restore backup. The installer stops/starts the service around it and falls back to
the MySQL client for older binaries that lack the restore command.

Menu item 4 option 2 imports a bundle from `panel-to-goboard-backup`; option 3 imports
loose SQL/settings/sessions; option 5 runs the legacy direct-DSN importer. Bundle and
loose-file imports verify data before writing, show a real dry-run, back up the target,
stop the service, run `goboard import --yes`, then start and health-check it. Old
sessions are written into the `session` table (`legacy_guid`) and do not need the old
Redis after import. See [migrate-v3board.md](migrate-v3board.md).

Bundle/loose imports use a disposable MySQL database named `goboard_import_*`. The
installer grants the GoBoard DB user privileges on `goboard\_import\_%` during fresh
install and makes a best-effort local grant before those menu actions. For an external
DB, grant it manually or set `GOBOARD_IMPORT_ADMIN_DSN` for the import command.
`goboard import-xboard` remains a direct-DSN shortcut and runs the existing backend
import flow with its own pre-import backup and service stop/start.

## CI

The release workflow runs on `v*` and numeric tags and on manual dispatch. The test job
starts MySQL 8, builds all four frontend packages, runs `go test -race` with the
migration/CRUD integration test, and runs `go vet`. The release job builds static
linux/amd64 and linux/arm64 binaries, includes the staff web bundle, generates
`checksums.txt`, builds an installer asset with the repository baked in, and publishes
a non-draft GitHub release. The workflow's `sed` substitution still targets the
`REPO=${GOBOARD_REPO:-...}` line at the top of `install.sh`.

**Release requirement:** the one-click installer downloads the latest Release, and after
installation it copies the Release's `install.sh` asset to `/usr/local/bin/goboard`.
Therefore a change to `install.sh` only reaches the complete one-click/menu path after it
is committed, pushed, and published by a new tag/Release (for example `v2.0.1`). Do not
reuse an already-published tag; bump the version and let `.github/workflows/release.yml`
build the Release assets before testing on a blank VPS.

## Benchmarking GoBoard vs YouyiBoard on the same VPS

`scripts/benchmark_compare.sh` compares the GoBoard process with a PHP/Laravel
YouyiBoard stack. It sums RSS from `ps`, samples idle CPU from `/proc`, and runs a
concurrent subscription request benchmark with `hey` (or a concurrent `curl` loop when
`hey` is not installed). It prints the percentage saved/improved for RAM, CPU,
requests/sec and p50/p95/p99 latency.

```bash
GOBOARD_TOKEN=<subscription-token> \
YOUYI_TOKEN=<subscription-token> \
sudo -E bash scripts/benchmark_compare.sh
```

Tokens are passed through environment variables and are not printed. The script uses
`/api/v1/client/subscribe?token=...` by default; override `GOBOARD_SUB_URL` or
`YOUYI_SUB_URL`, and the process patterns (`GOBOARD_PROCESS_PATTERN`,
`YOUYI_PROCESS_PATTERN`) for non-standard deployments. By default it counts the GoBoard
binary and PHP-FPM/Nginx/Redis/Artisan workers for YouyiBoard, excluding shared MySQL.
Use `BENCH_HTTP=0` to measure only RSS and CPU.

GoBoard limits subscriptions to 60 requests/minute per user token and 300/minute per
source IP. The default `REQUESTS=50` plus one warm-up request stays below the token
limit; you can raise it only with additional tokens or instances. The script reports
non-200 responses, so a 429 rate-limit result is visible instead of being counted as
capacity. For renderer throughput without HTTP or rate-limit noise, run:

```bash
cd backend
go test -run '^$' -bench 'BenchmarkRender' -benchmem ./internal/subscribe
```
