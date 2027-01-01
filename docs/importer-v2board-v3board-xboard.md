# Tổng hợp kỹ thuật — Importer V2Board / V3Board / Xboard

Tài liệu bàn giao cho người/agent khác cần hiểu, tích hợp hoặc port importer.
Đây là **tài liệu kỹ thuật của code Go**, không phải hướng dẫn người dùng cuối;
hướng dẫn vận hành nằm ở [`migrate-v3board.md`](migrate-v3board.md).

Thời điểm tổng hợp: 2027-01-01, theo working tree của GoBoard-Mod.

## 0. Kết luận ngắn

- Importer nằm trong `backend/internal/service/import*.go`, được gọi bởi
  `goboard import` trong `backend/cmd/goboard/import.go`.
- Nguồn có thể là **SQLite**, **MySQL DSN**, **`.sql`/`.sql.gz`**, hoặc **bundle
  `.tar.gz`**. Bundle được verify `SHA256SUMS` rồi nạp vào MySQL tạm.
- Toàn bộ dữ liệu ghi vào GoBoard nằm trong **một transaction**. Preview và lỗi
  giữa chừng đều rollback; DB đích phải trống (chỉ có admin).
- Session V2Board/V3Board/Xboard được ghi vào bảng GoBoard `session` với cột
  `legacy_guid`; token App cũ xác thực được **không cần Redis**.
- Importer **không phải module độc lập**: nó dùng trực tiếp model/schema, cấu
  hình, settings, billing và node của GoBoard. Cách tái sử dụng an toàn nhất là
  chạy binary GoBoard (sidecar) chứ không viết lại mapping bằng Bash/ngôn ngữ khác.

## 1. Sơ đồ luồng

```text
VPS nguồn (V2Board / V3Board / Xboard)
        │  panel-to-goboard-backup
        ▼
bundle .tar.gz                     .sql/.sql.gz          SQLite / MySQL DSN
        │                              │                        │
        └──────────────┬───────────────┘                        │
                       ▼                                        │
             goboard import (CLI)                               │
                       │                                        │
       ┌───────────────┼───────────────┐                        │
       ▼               ▼               ▼                        ▼
  bundle.Open     tempImportDB    sessions/settings      legacy.Open
  verify SHA      load SQL        (JSON/Redis)            read-only
       │               │               │                        │
       └───────────────┴───────┬───────┴────────────────────────┘
                               ▼
                      Importer.Run (một transaction)
                               │
                               ▼
               GoBoard MySQL: user, plan, orders, server,
               settings, session..., + ImportReport
                               │
                               ▼
                 VerifyImportCounts + báo cáo hậu kiểm
```

## 2. Thành phần và file

| Thành phần | File chính | Vai trò |
|---|---|---|
| CLI | `backend/cmd/goboard/import.go` | `importLegacy`, dry-run, preview, xác nhận, verify |
| Chuẩn bị nguồn | `backend/cmd/goboard/import_prepare.go` | chọn bundle/SQL/DSN, settings, sessions, Redis |
| DB tạm | `backend/cmd/goboard/import_dump.go` | tạo/drop DB tạm, nạp SQL, bỏ `DEFINER` |
| Báo cáo | `backend/cmd/goboard/import_report.go` | tổng kết, compat, `unmapped_external_nodes.json` |
| Bundle | `backend/internal/bundle/bundle.go` | giải nén an toàn, verify checksum |
| Reader nguồn | `backend/internal/legacy/legacy.go` | đọc SQLite/MySQL read-only, Row helper |
| Engine | `backend/internal/service/import.go` | transaction, mapping user/plan/order... |
| Mapping bổ sung | `import_devices.go`, `import_external.go`, `import_sessions.go`, `import_settings.go`, `import_servers.go`, `import_history.go`, `import_gifts.go` | từng nhóm bảng |
| Kiểm tra | `backend/internal/service/import_validate.go` | schema, duplicate key, target blockers, verify |
| Session | `backend/internal/compat/*` | parse PHP serialize, Redis export/fallback |
| Auth cũ | `backend/internal/api/legacy/auth.go` | nhận token cũ bằng `legacy_guid` |
| Schema | `backend/internal/store/migrations/00084_session_legacy_guid.sql` | thêm `session.legacy_guid` |
| Config | `backend/internal/config/config.go`, `config.yaml` | `compat.*` và Redis fallback |
| Menu | `install.sh` | menu `4)`, staging file, backup/stop/start |

## 3. CLI và cách chọn nguồn

### 3.1. Các flag

| Flag | Ý nghĩa / mặc định |
|---|---|
| `--from <path\|DSN>` | SQLite hoặc MySQL DSN. Nếu là `.tar.gz`/`.tgz`/`.sql`/`.sql.gz` thì tự nhận diện. |
| `--bundle <file>` | Bundle `.tar.gz`. Không dùng chung với `--from`/`--sql`. |
| `--sql <file>` | Nạp `.sql`/`.sql.gz` vào DB tạm. |
| `--settings-json <file>` | Settings JSON. Nếu bundle đã có `settings.json` thì bị từ chối. |
| `--sessions-json <file>` | Mảng JSON hoặc JSON Lines. Bỏ trống nếu dùng bundle/Redis. |
| `--redis-addr <host:port>` | Đọc session trực tiếp từ Redis. |
| `--redis-db <n>` | Mặc định `1`; flag nội bộ mặc định `-1` để biết người dùng có truyền hay không. |
| `--redis-prefix <p>` | Có thể lặp lại hoặc phân cách bằng dấu phẩy. |
| `--redis-password <p>` | Không khuyến nghị; dùng `GOBOARD_IMPORT_REDIS_PASSWORD`. |
| `--v3board-env <file>` | Suy ra Redis DB/prefix/address từ `.env`; nếu chưa có nguồn session thì tự đọc Redis. |
| `--allow-duplicate-email error\|skip\|rename` | Mặc định `error`. |
| `--sessions-json` / `--skip-sessions` | `--skip-sessions` không dùng chung với nguồn session khác. |
| `--unmapped-out <file>` | Đường dẫn `unmapped_external_nodes.json`. |
| `--dry-run` | Kiểm tra read-only theo nghĩa không ghi DB đích; vẫn tạo DB tạm và đọc nguồn. |
| `--yes` | Thực thi ngay; không dùng chung với `--dry-run`. |

Biến môi trường:

- `GOBOARD_IMPORT_FROM`: DSN/đường dẫn nguồn mặc định.
- `GOBOARD_IMPORT_REDIS_PASSWORD`: mật khẩu Redis, không đưa vào argv.
- `GOBOARD_IMPORT_ADMIN_DSN`: tài khoản có quyền tạo/xóa DB tạm nếu user GoBoard không có.
- `GOBOARD_DSN`, `GOBOARD_JWT_SECRET`, `GOBOARD_BACKUP_DIR`, `GOBOARD_MYSQL`,
  `GOBOARD_MYSQLDUMP`: cấu hình GoBoard chuẩn (`config.Load` yêu cầu JWT secret
  tối thiểu 32 byte, kể cả khi chỉ chạy `import`).

Thứ tự tự nhận diện trong `import_prepare.go`:

1. `--bundle` hoặc `--sql` nếu có.
2. `--from` (và `GOBOARD_IMPORT_FROM` nếu chưa có flag).
3. Nếu `--from` kết thúc bằng `.tar.gz`/`.tgz`: coi là bundle.
4. Nếu `--from` kết thúc bằng `.sql`/`.sql.gz`: coi là SQL cần nạp vào DB tạm.
5. Nếu không có nguồn và đang ở terminal: hỏi DSN/SQLite.
6. Bundle `.tar.gz`, SQL `.sql`/`.sql.gz` **không chạy trực tiếp**: luôn qua
   `bundle.Open` hoặc `tempImportDB`.

### 3.2. Menu `4)` của installer

```text
4) 数据库导入/恢复 (备份列表/外部路径/V2Board/V3Board/Xboard)
  1) 从备份目录选择一个 .sql.gz 恢复
  2) 从 bundle .tar.gz 导入（V2Board/V3Board/Xboard，推荐）
  3) 从散文件导入 .sql/.sql.gz（可选 settings.json/sessions.json）
  4) 输入外部 .sql / .sql.gz 绝对路径恢复
  5) 直接连接旧面板数据库导入（交互输入 DSN）
```

Option 2/3 trong installer:

1. copy file vào thư mục tạm `0700` cho user `goboard`;
2. chạy `goboard import ... --dry-run`;
3. hỏi xác nhận;
4. `goboard backup` DB đích;
5. `systemctl stop goboard`;
6. chạy `goboard import ... --yes`;
7. `systemctl start goboard` và health-check.

Importer **không tự backup/stop/start**. Các bước đó do installer đảm nhiệm;
chạy CLI trực tiếp phải tự dừng service và backup DB đích.

### 3.3. Hai chế độ kiểm tra khác nhau

- `goboard import --dry-run`: dùng `store.Connect` (không chạy migration), không
  gọi `Importer.Run`; chỉ đọc nguồn, target blockers, schema, session/settings.
  Đây là chế độ phải dùng trước khi ghi.
- `goboard import` không có `--yes` và không có `--dry-run`: thực hiện preview
  bằng cách chạy `Importer.Run(..., commit=false)` sau khi `store.Open` đã áp
  migration, rồi rollback. Đây là mô phỏng transaction, **không hoàn toàn
  read-only** ở mức schema. Menu installer dùng `--dry-run` để tránh điều này.

## 4. Bundle `.tar.gz`

Bundle do repo `panel-to-goboard-backup` tạo:

```text
<source_panel>-to-goboard-YYYYMMDD-HHMMSS.tar.gz
├── database.sql.gz
├── settings.json
├── sessions.json
├── env_meta.json
├── manifest.json
└── SHA256SUMS
```

`internal/bundle.Open` kiểm tra:

- chỉ chấp nhận regular file/directory; từ chối symlink, hardlink, thiết bị;
- chặn path traversal (`..`, absolute path, backslash);
- giới hạn 100 GiB sau giải nén và 100.000 entry;
- đọc `SHA256SUMS`, verify từng file bắt buộc **trước khi parse manifest**;
- từ chối file không có trong checksum, checksum thiếu/sai, entry trùng tên;
- hỗ trợ file nằm ở root archive hoặc trong một thư mục wrapper;
- đọc `manifest.json`:
  - `bundle_version` phải bắt đầu bằng `1.`;
  - `source_panel` một trong `v2board`, `v3board`, `xboard`;
  - `db_name` không rỗng;
  - `has_settings`/`has_sessions` phải khớp file thực tế;
  - phải có `database.sql.gz`.
- `Close()` xóa toàn bộ thư mục giải nén.

Bundle là **dữ liệu tin cậy**: checksum xác minh toàn vẹn, không phải chữ ký
xác thực nguồn. Không nạp bundle từ nguồn không tin cậy.

## 5. Database tạm và nạp SQL

### 5.1. Tạo DB tạm

`cmd/goboard/import_dump.go`:

- Tên DB: `goboard_import_<YYYYMMDD_HHMMSS>_<12 hex>`.
- Tạo bằng tài khoản MySQL đích; nếu có `GOBOARD_IMPORT_ADMIN_DSN` thì dùng DSN đó.
- `CREATE DATABASE ... CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci`.
- User MySQL của GoBoard cần quyền tạo/xóa database khớp
  `goboard_import_%`. Không cần `SUPER` hay quyền toàn cục.
- `Close`/defer drop DB tạm. Nếu process bị kill (SIGKILL) có thể còn sót; khi đó
  phải tự `DROP DATABASE` sau khi chắc chắn không còn import chạy.

### 5.2. Nạp file

- `.sql.gz` được giải nén bằng gzip; `.sql` đọc thẳng.
- Dùng MySQL client (`GOBOARD_MYSQL`, mặc định `mysql`), mật khẩu trong option
  file `0600`, không truyền qua argv.
- Chạy với `--one-database` và DB tạm.
- Bỏ các mệnh đề `DEFINER=...` trên DDL (routines/triggers/views) để user
  GoBoard không cần `SUPER`/`SET_ANY_DEFINER`; dữ liệu `INSERT` không bị sửa.
- `--one-database` bảo vệ khỏi ghi nhầm DB khác khi dump có `USE`.
- Dump của bundle không tạo `CREATE DATABASE`/`USE` vì backup tool không dùng
  `--databases`.

## 6. Reader nguồn — `internal/legacy`

- Hỗ trợ SQLite file và MySQL DSN.
- Mở **read-only transaction**; không sửa nguồn.
- `Row` helper: `Int`, `Text`, `Bool`, `Optional`, `Time`, `WallTime`, `List`,
  `Fields`, `Has`.
- `Each(table, required, fn)` đọc theo `ORDER BY id`; `EachUnordered` dùng cho
  bảng không có id, cụ thể Xboard `v2_settings`.
- `Exists`, `Count`, `Columns`, `CountDuplicates`.
- Bảng nguồn bắt buộc được khai báo trong `import_validate.go`:
  `v2_server_group`, `v2_plan`, `v2_user`, `v2_coupon`, `v2_order`,
  `v2_commission_log`, `v2_invite_code`, `v2_ticket`, `v2_ticket_message`,
  `v2_notice`, `v2_knowledge`.
- Bảng tùy chọn: `v2_payment`, `v2_user_devices`, `v2_traffic_reset_logs`,
  `v2_server_external`, `v2_stat_server`, `v2_stat_user`, `v2_mail_log`,
  `v2_admin_audit_log`, `v2_server_route`, `v2_mail_templates`,
  `v2_subscribe_templates`, `v2_gift_card_template`, `v2_gift_card_code`,
  `v2_gift_card_usage`, `v2_giftcard`.
- Node đọc theo một trong hai layout: `v2_server` hoặc `v2_server_<protocol>`.

## 7. Engine import — transaction và mapping

### 7.1. Transaction

`Importer.Run` mở một transaction GoBoard, chạy toàn bộ các bước, rồi commit
hoặc rollback. Mỗi bước lỗi đều trả lỗi và rollback toàn bộ, kể cả session,
settings và external node.

Thứ tự chính trong `importRun.all`:

1. `requireEmpty`: từ chối nếu DB đích đã có user thường, group, plan, server,
   coupon, order, invite code, ticket, notice, knowledge, payment, audit rule,
   gift, stat hoặc external node.
2. Tạm xóa admin do installer tạo.
3. `readConfig`, nhóm, plan, settings, server, route, external node, user.
4. Khôi phục/tạo lại admin.
5. Session cũ, thiết bị, coupon, payment, order, transaction, traffic reset.
6. Commission, invite code, balance, ticket, notice, knowledge, gift, mail,
   stats, audit log.
7. `keepManualCommission`.

`removeAdmins`/`restoreAdmins`: admin cài đặt sẵn được giữ/khôi phục; user cũ
trùng email admin được đặt làm admin nhưng dùng mật khẩu của lần cài GoBoard.

### 7.2. Batch

`bulkInsert` dùng `batchSize = 1000` dòng hoặc `maxBulkBytes = 1 MiB`, flush
theo ngưỡng nào đến trước. Mỗi bảng dùng một `INSERT ... VALUES (...),(...)...`.
Session cũng ghi theo batch.

### 7.3. Người dùng

- Giữ ID, email, bcrypt hash, uuid, subscribe token, plan, traffic, balance,
  commission, commission mode/rate, discount, inviter, telegram, is_admin,
  is_staff, banned, expired_at, last_login, created_at.
- Email normalize lowercase/trim. Trùng email xử lý theo policy:
  - `error`: dừng transaction;
  - `skip`: bỏ user, ghi note;
  - `rename`: đổi thành `local+<id>@domain` (có hậu tố tăng dần nếu cần).
- Hash mật khẩu chỉ giữ nếu là bcrypt. Nếu `password_algo` khác rỗng hoặc hash
  không phải bcrypt: ghi note và đặt hash vô dụng, user phải reset mật khẩu.
- UUID sai được sinh lại; subscribe token sai/trùng được sinh lại và ghi note.
- Inviter: đọc `invite_user_id`, fallback `inviter_id`; nối sau khi tất cả user
  đã vào DB.
- Session user ID giữ ID nguồn.

### 7.4. Plan

- Giữ ID, tên, traffic_limit, speed/device limit, reset method, visible,
  sellable, renewable, content, tags.
- Giá:
  - V2Board: các cột `week_price`, `month_price`, ... (đơn vị cent);
  - Xboard: cột `prices` JSON (đơn vị yuan, quy đổi sang cent).
- `week_price` → period `weekly`.
- `group_id`:
  - số nguyên;
  - JSON array;
  - chuỗi CSV.
  - GoBoard chỉ có một group/plan; lấy group đầu tiên tồn tại trong danh sách,
    các group còn lại ghi note.
- Nếu group không tồn tại, dùng/tạo group “未分组” và ghi note.

### 7.5. Các bảng nghiệp vụ khác

- **Order**: map `trade_no`, user, plan, period, status, type, total, coupon,
  discount, balance/surplus/refund, handling, commission, payment, created/
  paid/completed; suy ra `approval_source`.
- **Coupon**: code, type, value, limits, periods, plan IDs, start/end.
- **Payment**: map gateway, config, fee, enabled, legacy_uuid/legacy_method.
- **Invite code, commission log, ticket/message, notice, knowledge**: giữ ID và
  nội dung, bỏ bản ghi không có user/ticket cha.
- **Gift card, mail, stats, routes, audit log**: đọc nếu nguồn có bảng; không
  bịa dữ liệu khi bảng vắng.
- **Không import**: plugin, theme, cấu hình web server, certificate, file log
  của panel cũ, file theme.

## 8. Thiết bị (`v2_user_devices`)

- Nếu bảng vắng: bỏ qua.
- Giữ ID, user, device_id, name, platform, UA, IP, source, status, các mốc thời
  gian.
- `session_id` **không import**: session cũ là GUID Redis, không tương ứng
  session BIGINT GoBoard; để NULL.
- Status: 1 online, 2 idle/logout, 3 kicked, 4 waiting; legacy 0 → 2, số âm → 3.
- Device trùng user_id + device_id không được import; ghi note.
- Bật `compat.v3board_migration: true` để scheduler không kick thiết bị lúc boot.
- Device session không được liên kết tự động với session GoBoard đã import.

## 9. Settings

### 9.1. Nguồn

- Bundle: `settings.json` (nếu `has_settings`).
- `--settings-json`.
- Xboard: bảng `v2_settings` trong DB nguồn.

Nếu bundle đã có `settings.json` mà truyền thêm `--settings-json` → từ chối.
Xboard `v2_settings` thường **không có cột id**; importer dùng `EachUnordered`.
Giá trị có thể là plain text hoặc JSON string; `legacySettingValue` bỏ một lớp
JSON string để lấy value thật.

### 9.2. Mapping

Các nhóm được map gồm: site/app_name/app_url/logo/tos, subscription path và
flags, safe/captcha/email whitelist, invite/commission, server pull/push,
email/SMTP, Telegram, payment, và các field tương đương. Một số điểm cụ thể:

- `server_token` → nhóm `server`, key `node_key` (force).
- `subscribe_url` → danh sách `subscribe_urls`.
- `email_*` → cấu hình SMTP.
- `telegram_bot_*` → cấu hình Telegram.
- Payment row được import riêng qua `v2_payment`.
- Settings JSON nhận dạng object phẳng hoặc bọc trong key `v2board`; array
  value được chuyển thành JSON text để `legacyConfig.list` đọc.
- Setting đã được admin GoBoard sửa (customized) hoặc không có trong file mới
  sẽ không bị ghi đè bừa.
- Value không hợp lệ (ví dụ `server_token` quá ngắn, `email_host` không phải
  domain, URL sai) được ghi note và bỏ qua; admin nhập lại.
- Thiếu settings không chặn migration; report sẽ nhắc nhập node key, SMTP,
  payment, Telegram, app_name/app_url/subscribe_url.
- `LoadLegacySettingsJSON` chấp nhận object rỗng; CLI coi file rỗng là thiếu
  settings và cảnh báo.

## 10. Session cũ và auth App cũ

### 10.1. Dữ liệu vào

- Bundle: `sessions.json`.
- `--sessions-json`.
- Redis trực tiếp: `--redis-addr`, `--redis-db`, `--redis-prefix`.
- `--v3board-env`: suy ra Redis; nếu chưa có nguồn session khác thì importer đọc
  Redis để export.
- Không có nguồn session: vẫn migrate DB, nhưng phải giữ Redis fallback hoặc
  import bổ sung sau.

`sessions.json` chấp nhận mảng JSON hoặc JSON Lines; mảng rỗng `[]` hợp lệ và
được import với 0 session. File rỗng hoàn toàn bị từ chối.

Mỗi record:

```json
{
  "key": "v2board_database_v2board_cache:USER_SESSIONS_1",
  "user_id": 1,
  "raw_php_serialize": "a:1:{s:36:\"<guid>\";a:3:{...}}",
  "ttl_ms": 3600000
}
```

- Key dùng để đối chiếu user ID; nếu key và `user_id` mâu thuẫn, bỏ qua.
- `compat.ParseSessions` đọc **tất cả GUID** trong PHP serialize map. Mỗi GUID
  tạo một row session, cùng TTL của key.
- GUID phải in được ASCII, 1–64 ký tự.
- Chỉ import session cho user đã import vào GoBoard.
- GUID trùng trong cùng input được dedup.

### 10.2. Ghi vào GoBoard

Bảng `session` có thêm cột `legacy_guid` (migration 00084), unique index
`uk_session_legacy_guid`, ascii_bin, nullable. Row import:

```text
user_id     = user ID
audience    = 'user'
legacy_guid = GUID cũ
user_agent  = UA trong metadata
ip          = IP trong metadata
created_at  = login_at nếu có
last_seen_at= now
expires_at  = now + TTL còn lại
```

TTL:

- `ttl_ms > 0`: dùng đúng TTL còn lại (tối đa 10 năm).
- `ttl_ms = -1`: không có hạn → dùng 30 ngày.
- `ttl_ms = -2` hoặc <= 0: bỏ qua.
- Session import nằm trong cùng transaction với user.

### 10.3. Xác thực token App cũ

`backend/internal/api/legacy/auth.go` xử lý theo thứ tự:

1. JWT GoBoard; xác thực bằng `Accounts.Claims` + `Accounts.Verify`.
2. Nếu `compat.legacy_sessions: true`:
   - parse JWT cũ dạng `{"id": <userID>, "session": <guid>}`;
   - tìm row `session` theo `user_id + legacy_guid + expires_at > now`;
   - nếu tìm thấy, trả user và session ID; không cần Redis;
   - nếu không tìm thấy và `legacy_session_prefixes` có cấu hình, thử Redis
     fallback `<prefix>USER_SESSIONS_<userID>`;
   - Redis chỉ đọc; lỗi Redis không làm mất khả năng dùng session DB.
3. Token cũ không được tin chỉ vì payload: GUID phải có trong DB hoặc Redis.
4. Token App cũ không cần `APP_KEY` cũ; nếu `GOBOARD_JWT_SECRET` tình cờ trùng
   `APP_KEY` thì chữ ký JWT cũng được kiểm tra. Không nên đổi secret của
   GoBoard chỉ để làm việc này.

Config tối thiểu:

```yaml
compat:
  v2board_api: true
  legacy_subscribe: true
  legacy_callback: true
  v3board_migration: true
  legacy_sessions: true
  # Redis fallback chỉ cần khi chưa import session:
  # legacy_session_db: 1
  # legacy_session_prefixes: ["v2board_database_v2board_cache:"]
```

- Có thể thay khối YAML trên bằng các biến `GOBOARD_COMPAT_*` trong
  `/etc/goboard/goboard.env`; biến môi trường ưu tiên hơn `config.yaml`
  (xem [compat.md](compat.md)).
- `legacy_session_prefixes` **có thể bỏ trống** khi session đã import.
- `legacy_sessions: true` vẫn là cờ bật xác thực token cũ; nếu tắt, token cũ
  bị từ chối dù session row còn.
- `v2board_api: true` cần để mount các route legacy.
- Redis fallback chỉ được khởi tạo khi có prefix.
- Session DB cũng giúp `getQuickLoginURL`, `getActiveSession`,
  `removeActiveSession` quản lý được; session chỉ đọc Redis thì vẫn không.

### 10.4. Redis export

`compat.ExportSessions`:

- dùng `SCAN` cho từng prefix, không dùng `KEYS`;
- đọc raw bằng `GET`, TTL bằng `PTTL`;
- bỏ key hết hạn (`PTTL = -2`);
- giữ `-1` (không hạn);
- đọc read-only, không ghi/xóa Redis;
- mật khẩu Redis nằm trong Redis options của driver Go, không đưa vào argv và
  không ghi log. Công cụ backup riêng dùng `REDISCLI_AUTH` cho `redis-cli`.

## 11. External node

`v2_server_external` là bảng tùy chọn. `importExternalNodes`:

- đọc các cột `name`, `group_id`, `plan_ids`, `config`, `show`, `sort`,
  `ddns_*`, `proxy_*`, `cf_*`, `health` cơ bản;
- parse config JSON của YouyiBoard/V3Board:
  - protocol: vless, vmess, trojan, shadowsocks, hysteria/hysteria2, tuic,
    anytls, naive, mieru, socks;
  - network: tcp, ws, grpc, http, xhttp (splithttp → xhttp); h2 → http;
  - TLS 0/1/2 → none/tls/reality; auth → fixed UUID/password/username;
  - TLS settings → SNI/fingerprint/Reality key/short ID;
  - network settings → path/host/headers/serviceName/XHTTP extra;
  - flow, cipher, obfs, obfs_password, congestion, UDP relay, disable SNI,
    zero-RTT.
- gọi `normalizeExternalConfig` của GoBoard để validate/chuẩn hóa.
- group/plan ID chỉ được giữ nếu đã import; ID không tồn tại bị bỏ.
- Insert vào `v2_server_external`; không migrate ID nguồn.
- DDNS bật nhưng thiếu domain/source/token/update URL → tắt DDNS và ghi note.
- `probe_type`/health mode: `url_test`/`http` → `url`, `icmp` → `icmp`,
  còn lại `tcp`.
- Không map được: **không fail migration**. Ghi vào
  `ImportReport.UnmappedExternal` và file `unmapped_external_nodes.json`.
  Gồm ID, tên, lý do, raw config.
- Các transport không hỗ trợ (ví dụ `httpupgrade`) bị đưa vào báo cáo unmapped.
- Không migrate `node_group_id`, trạng thái health cũ, token DDNS ở dạng khác.
- File báo cáo mặc định:
  `$GOBOARD_BACKUP_DIR/import-reports/unmapped_external_nodes.json` hoặc
  `--unmapped-out`. File `chmod 600`; raw config có thể chứa secret.

## 12. Kiểm tra trước/sau và báo cáo

### 12.1. `--dry-run`

`runImportDryRun` không gọi `Importer.Run` và không migration target. Nó:

- mở nguồn read-only;
- kiểm tra bảng/cột bắt buộc;
- đếm row, duplicate key (email/token/uuid/telegram/trade_no/coupon/invite/
  device);
- kiểm tra target blockers bằng `store.Connect` (không ghi);
- hiển thị settings/session source, policy email trùng;
- kiểm tra `v2_settings` nếu có;
- cảnh báo thiếu settings/session;
- trả lỗi nếu có issue (email trùng với policy `error`, target có dữ liệu...).

### 12.2. Sau khi commit

- `VerifyImportCounts` đối chiếu nguồn/target cho các bảng chính và bảng tùy
  chọn; target table vắng hiển thị `?`.
- `printPostMigrationSummary`: session GUID đã import, settings đã nạp,
  external unmapped.
- `printPostImportCompat`: in khối `compat` gợi ý. Khi session đã import, Redis
  fallback được comment; nếu chưa import, prefix Redis được in để giữ App cũ.
- `unmapped_external_nodes.json` được ghi nếu có record không map.
- Report CLI gồm `ImportReport.Counts` (`Read`, `Imported`), `Notes` (text, số
  lượng, vài example) và `UnmappedExternal`.

### 12.3. Ràng buộc target

- Target phải là DB GoBoard mới, chỉ có admin do installer tạo.
- Không có merge ID. DB có business data sẽ bị từ chối ở cả preflight và
  transaction.
- `--yes`/preview không thay thế backup; nên backup + dừng service trước khi
  ghi (menu installer làm việc này).
- So sánh source/target DSN trực tiếp được kiểm tra để tránh import DB vào
  chính nó; DB tạm được tạo riêng.

## 13. Điều kiện MySQL và tích hợp repo quản trị DB

- Target MySQL 8.0.19+ (GoBoard yêu cầu).
- Importer cần MySQL client cho bundle/SQL (`GOBOARD_MYSQL`/`GOBOARD_MYSQLDUMP`).
- User MySQL của Panel cần:
  - quyền trên database GoBoard;
  - quyền tạo/xóa database tạm khớp `goboard_import_%`.
- Với MySQL quản lý bởi repo khác, grant cần được thêm ở repo đó:
  ```sql
  GRANT ALL PRIVILEGES ON `goboard\_import\_%`.* TO 'goboard_user'@'<PANEL_IP>';
  ```
  Dấu `_` phải escape khi tạo pattern. Không cấp cho host `%`; không cấp global.
- Nếu user GoBoard không tự tạo DB tạm được, có thể đặt
  `GOBOARD_IMPORT_ADMIN_DSN` bằng tài khoản có quyền; importer dùng tài khoản
  này cho DB tạm rồi drop.
- Nếu importer được chạy trên VPS MySQL thay vì Panel VPS, cần:
  - GoBoard binary cùng phiên bản với Panel;
  - MySQL user local riêng;
  - dừng GoBoard Panel trước khi ghi (không tự stop/start remote service);
  - cấu hình `GOBOARD_DSN` trỏ local, JWT secret >=32 byte.
- GoBoard không có HTTP import API; chỉ có CLI `goboard import` và menu installer.
- Nếu DB tạm bị bỏ lại sau crash: kiểm tra
  `SHOW DATABASES LIKE 'goboard_import_%';`, drop khi chắc chắn không có import
  đang chạy.

## 14. Phụ thuộc và ghi chú khi port sang repo khác

### 14.1. Không nên port thô

Các package dễ tách:

- `internal/bundle`: verify/extract bundle;
- `internal/compat`: PHP serialize + Redis export/fallback;
- `internal/legacy`: đọc SQLite/MySQL read-only.

Các phần gắn chặt với GoBoard:

- `internal/service/import*.go`: mapping dùng `db.User`, `Plan`, `Order`,
  `Server`, settings, billing, node, helper `normalizeEmail`,
  `newSubscribeToken`, `legacyConfig`, models;
- `internal/store` + migrations: importer ghi vào schema GoBoard; port phải có
  đầy đủ schema/migration;
- `internal/config`, `internal/api/legacy`, JWT/session auth.

Vì vậy cách an toàn nhất để đưa importer sang hệ thống khác là **dùng chính
binary GoBoard như sidecar/CLI**, không viết lại map bảng bằng Bash/ngôn ngữ
khác. Nếu buộc phải port code, phải port cả schema/model/settings/auth hoặc
định nghĩa lại toàn bộ contract.

### 14.2. Contract cần giữ nếu tích hợp

- Nguồn bảng `v2_*` hoặc SQLite/MySQL tương ứng.
- Target schema GoBoard (tối thiểu bảng `user`, `plan`, `orders`, `server`,
  `session`, settings, external node, devices).
- Quyền MySQL tạo/xóa DB tạm.
- Cùng phiên bản GoBoard giữa importer và panel.
- `legacy_guid` + auth compat nếu cần giữ App cũ đăng nhập.
- Backup/stop/start service do hệ thống quản trị thực hiện.

### 14.3. Giới hạn đã biết

- DB đích phải trống; không merge/không import đè.
- Importer đọc toàn bộ session đã export vào RAM; bộ nhớ tỷ lệ với số session.
- Chỉ hiểu PHP serialize của Laravel/V2Board-style session; định dạng khác bị bỏ.
- External node chỉ map các field cơ bản/đã biết; record lạ được báo cáo.
- Settings mapping chỉ gồm các key đã định nghĩa; key lạ bị bỏ qua.
- Mật khẩu chỉ giữ bcrypt; MD5/SHA/Argon khác phải reset.
- Không import plugin, theme, chứng chỉ, cấu hình web server, log panel cũ.
- Token App cũ cần `compat.legacy_sessions: true`; Redis chỉ là fallback.
- TTL session `-1` bị giới hạn 30 ngày; TTL dương giữ tối đa 10 năm.
- Một số hành vi phụ thuộc version GoBoard (migration, API legacy, UI admin).

## 15. Kiểm thử

Các test hiện có:

- `internal/bundle/bundle_test.go`: bundle hợp lệ, checksum sai, file ngoài
  checksum, path traversal, symlink.
- `internal/compat/sessions_test.go`: parse PHP session, nhiều GUID, fallback
  prefix, OpenStore không prefix.
- `internal/api/legacy/auth_test.go`: token cũ qua Redis và DB; DB session
  không Redis; token thiếu session bị từ chối.
- `internal/service/import_sessions_test.go`: JSON array/JSONL, TTL, GUID,
  stats, duplicate email policy, rename, group ID.
- `internal/service/import_settings_test.go`: Xboard setting JSON string/no-id.
- `internal/service/import_external_test.go`: mapping external node, transport.
- `internal/service/import_mysql_integration_test.go`: rollback khi email trùng,
  ghi session vào MySQL thật.
- `cmd/goboard/import_dump_test.go`: bỏ DEFINER.
- `cmd/goboard/import_report_test.go`: báo cáo external, path, prefix YAML.
- `internal/service/import_validate_test.go`, `import_devices_test.go`,
  `import_v3board_test.go`, `internal/legacy/query_test.go`.

Lệnh:

```bash
cd backend
go vet ./...
go test -race -count=1 ./...

# Integration test MySQL (disposable):
GOBOARD_TEST_DSN='user:pass@tcp(127.0.0.1:3306)/goboard_test?parseTime=true&charset=utf8mb4' \
GOBOARD_IMPORT_TEST_ADMIN_DSN='root:pass@tcp(127.0.0.1:3306)/mysql?parseTime=true' \
go test -race -count=1 ./...
```

Không trỏ các DSN test vào production. Test importer dùng tài khoản tạo DB tạm
tên `goboard_import_it_*`; test store dùng DB `goboard_test`.

## 16. Danh mục file chính

- [`backend/cmd/goboard/import.go`](../backend/cmd/goboard/import.go)
- [`backend/cmd/goboard/import_prepare.go`](../backend/cmd/goboard/import_prepare.go)
- [`backend/cmd/goboard/import_dump.go`](../backend/cmd/goboard/import_dump.go)
- [`backend/cmd/goboard/import_report.go`](../backend/cmd/goboard/import_report.go)
- [`backend/cmd/goboard/maintenance.go`](../backend/cmd/goboard/maintenance.go)
- [`backend/internal/bundle/bundle.go`](../backend/internal/bundle/bundle.go)
- [`backend/internal/legacy/legacy.go`](../backend/internal/legacy/legacy.go)
- [`backend/internal/service/import.go`](../backend/internal/service/import.go)
- [`backend/internal/service/import_validate.go`](../backend/internal/service/import_validate.go)
- [`backend/internal/service/import_sessions.go`](../backend/internal/service/import_sessions.go)
- [`backend/internal/service/import_settings.go`](../backend/internal/service/import_settings.go)
- [`backend/internal/service/import_external.go`](../backend/internal/service/import_external.go)
- [`backend/internal/service/import_devices.go`](../backend/internal/service/import_devices.go)
- [`backend/internal/service/import_v3board.go`](../backend/internal/service/import_v3board.go)
- [`backend/internal/compat/sessions.go`](../backend/internal/compat/sessions.go)
- [`backend/internal/compat/export_sessions.go`](../backend/internal/compat/export_sessions.go)
- [`backend/internal/compat/phpserial.go`](../backend/internal/compat/phpserial.go)
- [`backend/internal/api/legacy/auth.go`](../backend/internal/api/legacy/auth.go)
- [`backend/internal/store/migrations/00084_session_legacy_guid.sql`](../backend/internal/store/migrations/00084_session_legacy_guid.sql)
- [`install.sh`](../install.sh)
- [`docs/migrate-v3board.md`](migrate-v3board.md)

Repo backup tạo bundle: `panel-to-goboard-backup`.
