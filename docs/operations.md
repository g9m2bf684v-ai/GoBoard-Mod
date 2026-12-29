# Installation and operations

`install.sh` is both a one-click installer and a systemd operations menu. It installs
the `goboard` service under `/usr/local/goboard`, writes `/etc/goboard/goboard.env`,
keeps backups under `/usr/local/goboard/backups` (configurable), and installs the menu
wrapper as `/usr/local/bin/goboard`. The backend binary is
`/usr/local/goboard/goboard`; the wrapper in `/usr/local/bin/goboard` is what the
documented `goboard backup`, `goboard restore`, and other shortcuts invoke.

## Requirements

- Linux with systemd and root access.
- MySQL **8.0.19 or newer** (MariaDB is not supported) and an existing database/user.
- `curl`; also `sha256sum` (or `shasum`), `flock`, `tar`, `gzip`, and `systemctl`.
  `jq`, `python3`, or `perl` improves GitHub release JSON parsing; an awk fallback is
  used when none is installed.
- A TTY for interactive installs. Piped installation is safe: the installer never reads
  prompts from the script's stdin; every prompt uses `/dev/tty`.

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
The installer still needs MySQL details and an administrator email; in a terminal those
prompts appear on `/dev/tty`. For a fully non-interactive run, also export
`GOBOARD_DB_HOST`, `GOBOARD_DB_PORT`, `GOBOARD_DB_NAME`, `GOBOARD_DB_USER`,
`GOBOARD_DB_PASSWORD`, `GOBOARD_ADMIN_EMAIL` (and optionally `GOBOARD_DOMAIN`). Without
`/dev/tty` and without those values it fails with a clear message instead of hanging.

If Nginx or Caddy is already installed, a fresh install writes a dedicated reverse-proxy
site for the domain, validates it (`nginx -t` or `caddy validate`), and reloads it. With
`--email` it also tries Certbot or acme.sh for TLS. If neither proxy is present, the
domain is saved and the installer warns instead of touching the system. The DNS record
must already point at the server for certificate issuance to succeed.

The installer downloads the architecture-specific release, verifies the SHA-256 value
from `checksums.txt`, creates the schema and first administrator, installs the binary,
user/admin/staff web bundles, systemd unit and config, starts the service, and waits up
to 30 seconds for `/api/v1/user/config`. The generated administrator password is shown
once.

## Flags and environment

```text
--domain <host>     panel hostname; required for automatic fresh installs
--port <port>       fresh-install listen port, default 8080; on update, changes GOBOARD_LISTEN
--email <email>     administrator email; also used for Certbot/acme.sh
--repo <owner/repo> default g9m2bf684v-ai/GoBoard-Mod, or GOBOARD_REPO
--token <pat>       GitHub token for private repositories, or GITHUB_TOKEN
--version <tag>     release tag; default latest (also GOBOARD_VERSION)
-h, --help          usage
```

`GOBOARD_REPO` and `GOBOARD_VERSION` are read from the environment. `GOBOARD_DOMAIN` and
`GOBOARD_ADMIN_EMAIL` are also accepted. Do not commit this file while a token is in the
environment or shell history.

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

The menu has ten top-level entries:

1. Update GoBoard-Mod to latest or a specific release.
2. Rollback: choose a rollback point, then binary+web only (keeps current DB) or
   binary+web+DB snapshot (red warning). The default is the newest point.
3. Backup submenu: immediate manual backup, automatic-backup settings (time, retention,
   S3/MinIO, `.json` records), and backup listing.
4. Import/restore: backup list, arbitrary absolute `.sql`/`.sql.gz`, or the existing
   Xboard/v2board importer.
5. Update MySQL 8.0: shows current and apt/dnf candidate, blocks MariaDB and non-8.0
   major versions, requires a full DB backup, upgrades packages while preserving
   `my.cnf`/data, restarts MySQL, then restarts and health-checks GoBoard-Mod.
6. Update RabbitMQ only when it is installed. When it is absent it prints the exact
   message: `GoBoard-Mod hiện không sử dụng RabbitMQ và máy chủ chưa cài đặt — không cần
   cài thêm để tiết kiệm tài nguyên VPS`.
7. Other system components: All-in-one Check, Nginx, Caddy, Certbot/acme.sh, certificate
   renewal (dry-run or real), essential OS packages, security updates, installer-script
   update, and domain/proxy reconfiguration. Installer-script changes are syntax-checked
   with `bash -n` before replacing `/usr/local/bin/goboard`.
8. Service control: start, stop, restart, status, live `journalctl -f` logs, and the
   component version table.
9. Connection information and paths. No DB password or JWT secret is printed; open
   `/etc/goboard/goboard.env` yourself if you need those values.
10. Exit.

Dangerous menu actions require `[y/N]` confirmation. Each menu selection is guarded by
the installer lock; `systemctl is-active` and the local health endpoint are checked after
starts and updates.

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

The existing backend auto-backup is retained unchanged: default 03:30, default retention
7, gzip-compressed SQL plus a same-name `.json` sidecar (`goboard-....sql.gz.json`), and optional S3/MinIO upload. Settings
are stored by the backend and exposed through `goboard backup-settings` and the menu.

Manual backup intentionally uses `mysqldump --single-transaction --routines --triggers`.
The installer runs the normal backend backup command through a temporary `mysqldump`
wrapper that adds those options, so the backend still writes the `.sql.gz` file, the
`.json` record, and (when configured) the S3 upload. The installer then verifies
`gzip -t`, rejects zero-byte files, and prints the path and size.

```bash
goboard backup
goboard backup-settings --show
goboard backup-settings --time 04:00 --keep 14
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
the MySQL client for older binaries that lack the restore command. The Xboard/v2board
importer is menu item 4 option 3, or `goboard import-xboard`; it runs the existing
backend `import` flow and also gets a mandatory pre-import backup and service stop/start.

## CI

The release workflow runs on `v*` and numeric tags and on manual dispatch. The test job
starts MySQL 8, builds all four frontend packages, runs `go test -race` with the
migration/CRUD integration test, and runs `go vet`. The release job builds static
linux/amd64 and linux/arm64 binaries, includes the staff web bundle, generates
`checksums.txt`, builds an installer asset with the repository baked in, and publishes
a non-draft GitHub release. The workflow's `sed` substitution still targets the
`REPO=${GOBOARD_REPO:-...}` line at the top of `install.sh`.
