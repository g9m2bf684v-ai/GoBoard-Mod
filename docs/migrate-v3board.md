# Migrate V2Board / V3Board / Xboard → GoBoard-Mod

GoBoard-Mod nhận dữ liệu từ **V2Board**, **V3Board** và **Xboard** qua:

1. **bundle `.tar.gz`** do repo `panel-to-goboard-backup` tạo (khuyến nghị);
2. **file rời** `.sql`/`.sql.gz` + `settings.json` + `sessions.json`;
3. **kết nối trực tiếp** DB cũ (`--from`), có thể kèm Redis/sessions.

Cả ba đường đều đi qua importer transaction của `goboard import`. Importer
không ghi đè schema GoBoard bằng SQL thô; nó đọc nguồn trong transaction
read-only, map sang schema đích và ghi theo batch **500–1000 dòng** trong một
transaction. Lỗi giữa chừng sẽ rollback sạch.

> Chỉ chạy trên DB đích mới/trống. Luôn `--dry-run`, backup DB đích, dừng
> `goboard` và giữ backup cũ trước khi chạy `--yes`. Không chạy thử trên DB
> production.

## 1. Bundle `panel-to-goboard-backup`

Trên VPS cũ (V2Board/V3Board/Xboard), chạy tool backup độc lập. Tool chỉ đọc
nguồn và tạo một file:

```text
v3board-to-goboard-YYYYMMDD-HHMMSS.tar.gz
├── database.sql.gz
├── settings.json       # nếu có PHP CLI / bảng v2_settings
├── sessions.json       # USER_SESSIONS_* đang hoạt động
├── env_meta.json       # metadata .env; không chứa DB/Redis password
├── manifest.json
└── SHA256SUMS
```

Cách dùng:

```bash
# dry-run: chỉ in loại panel, DB, Redis prefix, số key session ước tính
sudo bash backup.sh --dry-run --panel-dir /www/wwwroot/old-panel.example.com

# tạo bundle
sudo bash backup.sh --panel-dir /www/wwwroot/old-panel.example.com \
  --out-dir /root/goboard-migration-backups
```

Tool tự dò `/www/wwwroot/*`, `/opt/*`, `/var/www/*` và bind mount Docker. Có
thể dùng `--redis-container <name>` khi `redis-cli` nằm trong container. Nếu
chủ ý bỏ session, dùng `--skip-redis`; khi đó khách App cũ sẽ phải đăng nhập
lại hoặc dùng Redis fallback.

`settings.json` được xuất read-only từ `config/v2board.php` (V2Board/V3Board)
hoặc bảng `v2_settings` (Xboard). Thiếu PHP CLI chỉ là cảnh báo; dữ liệu DB vẫn
được đóng gói. `SHA256SUMS` được tạo trước khi nén; importer từ chối bundle nếu
checksum sai, thiếu file hoặc có file không nằm trong danh sách. Khi nạp SQL
vào DB tạm, importer bỏ mệnh đề `DEFINER=...` trên DDL (routines/triggers/views)
để user MySQL của GoBoard không cần `SUPER`/`SET_ANY_DEFINER`; dữ liệu `INSERT`
không bị sửa.

## 2. Nhập bundle trong menu 4)

```text
4) 数据库导入/恢复 (备份列表/外部路径/V2Board/V3Board/Xboard)
  1) 从备份目录选择一个 .sql.gz 恢复
  2) 从 bundle .tar.gz 导入（V2Board/V3Board/Xboard，推荐）
  3) 从散文件导入 .sql/.sql.gz（可选 settings.json/sessions.json）
  4) 输入外部 .sql / .sql.gz 绝对路径恢复
  5) 直接连接旧面板数据库导入（交互输入 DSN）
```

Chọn `2`, nhập đường dẫn `.tar.gz`. Menu:

1. copy bundle vào thư mục tạm `chmod 700` mà user `goboard` đọc được;
2. chạy `goboard import --bundle ... --dry-run` (chỉ đọc);
3. hỏi xác nhận;
4. `goboard backup` DB đích, dừng service;
5. chạy `goboard import --bundle ... --yes`;
6. bật lại service và kiểm tra health.

Nếu user MySQL của GoBoard chưa có quyền tạo DB tạm, chạy lệnh sau một lần
(hoặc dùng `GOBOARD_IMPORT_ADMIN_DSN`):

```sql
GRANT ALL PRIVILEGES ON `goboard\_import\_%`.* TO 'goboard'@'127.0.0.1';
GRANT ALL PRIVILEGES ON `goboard\_import\_%`.* TO 'goboard'@'localhost';
```

Bản cài mới đã tự cấp quyền này; menu import cũng cố gắng cấp lại trên MySQL
local nếu root dùng được. Import bundle cần **MySQL** (không phải SQLite) vì
dump được nạp vào database tạm `goboard_import_*` rồi importer đọc từ đó.

### CLI tương đương

```bash
# bundle phải đọc được bởi user goboard
sudo -u goboard /usr/local/goboard/goboard import \
  --bundle /var/tmp/import/v3board-to-goboard-YYYYMMDD-HHMMSS.tar.gz --dry-run

# sau khi backup và stop service
sudo -u goboard /usr/local/goboard/goboard import \
  --bundle /var/tmp/import/v3board-to-goboard-YYYYMMDD-HHMMSS.tar.gz --yes
```

Với DB cũ còn sống:

```bash
export GOBOARD_IMPORT_FROM='v3user:v3pass@tcp(127.0.0.1:3306)/v3board?parseTime=true'
sudo -E -u goboard /usr/local/goboard/goboard import --dry-run \
  --settings-json /path/settings.json \
  --redis-addr 127.0.0.1:6379 --redis-db 1 \
  --redis-prefix 'v2board_database_v2board_cache:'
```

Mật khẩu Redis không nên nằm trong lịch sử shell. Dùng
`GOBOARD_IMPORT_REDIS_PASSWORD` hoặc `--v3board-env`; `--redis-password` cũng
được hỗ trợ nhưng sẽ lộ trên argv của tiến trình.

## 3. Các flag importer

| Flag | Ý nghĩa |
|---|---|
| `--bundle <file>` | Đọc bundle `.tar.gz`; tự verify `SHA256SUMS`, nạp SQL vào DB tạm rồi xóa. |
| `--sql <file>` | Nạp `.sql`/`.sql.gz` vào DB tạm để import. |
| `--from <path/DSN>` | SQLite/MySQL DSN trực tiếp; `.tar.gz`/`.sql` được tự nhận diện. |
| `--sessions-json <file>` | Import session cũ (mảng JSON hoặc JSON Lines). |
| `--redis-addr`, `--redis-db`, `--redis-prefix` (lặp lại), `--redis-password` | Đọc session trực tiếp từ Redis cũ (chỉ `SCAN`/`GET`/`PTTL`). |
| `--settings-json <file>` | Cấu hình xuất từ `config/v2board.php`; bundle có `settings.json` thì tự dùng. |
| `--v3board-env <file>` | Suy ra Redis DB/prefix/address từ `.env`, dùng cho compat và fallback session. |
| `--allow-duplicate-email error|skip|rename` | Xử lý email trùng; mặc định `error` để admin quyết định ở bước dry-run. |
| `--unmapped-out <file>` | Ghi danh sách external node chưa chuyển được. |
| `--skip-sessions` | Chủ ý không import session; phải giữ Redis fallback. |
| `--yes` | Thực thi. Không dùng cùng `--dry-run`. |

### Preflight `--dry-run`

Dry-run cam kết:

- không gọi `store.Open`/migration và không ghi dòng nào vào DB đích;
- liệt kê bảng nguồn, số dòng, lỗi schema/khóa trùng;
- hiển thị số key/GUID session và số settings sẽ import;
- cảnh báo nếu thiếu `settings.json`, thiếu session hoặc DB đích chưa trống;
- kiểm tra DB đích bằng `store.Connect`, không sửa cấu trúc.

DB đích có dữ liệu sẽ bị từ chối. Không có cơ chế merge ID vì GoBoard giữ ID
nghiệp vụ và khóa ngoại; hãy dùng DB đích mới.

## 4. Session cũ — không cần giữ Redis

Session cũ là map GUID trong `USER_SESSIONS_<userID>` (Laravel/PHP serialize).
Importer đọc từ `sessions.json` hoặc Redis và ghi mỗi GUID thành một dòng
`session`:

```text
user_id     = user cũ
audience    = 'user'
legacy_guid = GUID trong auth_data
expires_at  = now + TTL còn lại
```

Token App cũ (`auth_data` JWT, payload `{"id":...,"session":GUID}`) được
compat xác thực bằng cặp `user_id + legacy_guid` trong bảng `session`. Khi
không tìm thấy, GoBoard mới thử Redis nếu `legacy_session_prefixes` được cấu
hình. Vì vậy sau khi import thành công, **có thể tắt Redis cũ** mà khách đang
dùng App không bị đăng xuất.

Sau import, dán vào `/etc/goboard/config.yaml` (hoặc `GOBOARD_CONFIG`):

```yaml
compat:
  v2board_api: true
  legacy_subscribe: true
  legacy_callback: true
  v3board_migration: true
  legacy_sessions: true
  # fallback Redis cũ (không bắt buộc khi session đã import):
  # legacy_session_db: 1
  # legacy_session_prefixes: ["v2board_database_v2board_cache:"]
```

Có thể thay khối YAML trên bằng biến môi trường `GOBOARD_COMPAT_*` trong
`/etc/goboard/goboard.env` (xem [compat.md](compat.md)); biến môi trường ưu tiên hơn
`config.yaml`.

`legacy_sessions: true` là cờ bật xác thực token cũ. `legacy_session_prefixes`
có thể bỏ trống khi phiên đã nằm trong DB; GoBoard không mở kết nối Redis nếu
không có prefix. Mỗi phần tử có thể là prefix cache (`v2board_database_v2board_cache:`)
hoặc prefix đầy đủ kết thúc bằng `USER_SESSIONS_`. `legacy_session_db` mặc định `1` (Laravel cache). Nếu chưa
import session, phải giữ cả Redis lẫn prefix. Thông tin Redis có thể lấy từ
`bash backup.sh --dry-run` hoặc `--v3board-env /path/.env`.

- TTL còn lại được giữ. `PTTL=-1` (không hết hạn) được đổi thành 30 ngày để
  tránh phiên tồn tại vĩnh viễn.
- GUID phải là ASCII in được, tối đa 64 ký tự; giá trị PHP serialize không đọc
  được sẽ ghi vào báo cáo chứ không làm hỏng cả migration.
- `--skip-sessions` hoặc bundle thiếu `sessions.json` thì vẫn migrate DB; phải
  giữ Redis cũ và bật prefix cho đến khi import bổ sung session.

### Không cần đổi `GOBOARD_JWT_SECRET` thành `APP_KEY` cũ

Token cũ được chấp nhận nhờ GUID khớp DB (hoặc Redis fallback), không phải nhờ
chữ ký JWT GoBoard. Nếu đặt `GOBOARD_JWT_SECRET` bằng `APP_KEY` cũ thì chữ ký
JWT cũng được kiểm tra, nhưng mọi token GoBoard hiện tại sẽ đổi secret. Cân
nhắc trước khi làm việc đó.

## 5. Mapping dữ liệu

| Nguồn | GoBoard-Mod | Ghi chú |
|---|---|---|
| `v2_user` | `user` | Giữ ID, email, bcrypt hash, uuid, token, plan, traffic, balance, commission, inviter, is_admin, **is_staff**. |
| `v2_plan` | `plan` | Giữ ID; **`week_price` → `weekly`**; `group_id` chấp nhận số, JSON array hoặc CSV (chỉ giữ một group, có cảnh báo). |
| `v2_order` | `orders` | Giữ ID/`trade_no`; map status, period, type, tiền, commission; suy ra `approval_source`. |
| `v2_coupon` | `coupon` | Bảng/tuần/giới hạn dùng. |
| `v2_payment` | `payment` | Giữ ID; lưu `legacy_uuid`/`legacy_method`. |
| `v2_invite_code` | `invite_code` | |
| `v2_commission_log` | `commission_log` | |
| `v2_notice` | `notice` | |
| `v2_knowledge` | `knowledge` | Giữ language/category/title/body. |
| `v2_ticket` / `v2_ticket_message` | `ticket` / `ticket_message` | |
| `v2_server_group` | `server_group` | |
| `v2_server_*` / `v2_server` | `server` | Hỗ trợ layout một bảng và mỗi protocol một bảng. |
| `v2_user_devices` | `v2_user_devices` | Giữ status 1–4; `session_id` NULL; không kick thiết bị. |
| `v2_settings` | `setting` | Xboard/V3Board. V3Board thường dùng `--settings-json`. |
| `v2_server_external` | `v2_server_external` | Tự chuyển các trường cơ bản; ghi báo cáo các dòng không map được. |
| `v2_subscription` | — | GoBoard dùng mô hình 1 user = 1 plan. |

### Trường đặc biệt

- **`week_price`**: map sang period `weekly` trong `plan.prices`.
- **`approval_source`**: có `payment_id` và tiền > 0 → `payment`; balance > 0 →
  `balance`; coupon/0 đồng → `free_coupon`; còn lại NULL. Chỉ phục vụ
  commission/audit, không đổi tiền/trạng thái.
- **`is_staff`**, **`balance`**, **`commission_balance`**, **`expired_at`**,
  **`u`**, **`d`**, **`transfer_enable`**, **`uuid`**, **`token`**: giữ như
  nguồn; token/uuid/password không hợp lệ được sửa hoặc báo, xem report.
- **`invite_user_id` / `inviter_id`**: chấp nhận cả hai tên; nối sau khi toàn bộ
  user đã nạp.
- **Thiết bị**: status 1 online, 2 idle/logout, 3 kicked, 4 waiting được giữ;
  legacy 0 → 2, số âm → 3. Bật `compat.v3board_migration: true` để scheduler
  không kick thiết bị vừa migrate lúc boot.
- **External node**: map `name/host/port/protocol/network/TLS/auth/uuid/password`,
  DDNS và **probe_type** cơ bản. Cấu trúc JSON lạ hoặc transport GoBoard không
  hỗ trợ (ví dụ `httpupgrade`) không làm fail migration; ID/tên/lý do/config
  được ghi vào `unmapped_external_nodes.json`.

### Email trùng

Mặc định `--allow-duplicate-email error`: dry-run báo lỗi và dừng để admin chọn.
`skip` bỏ user trùng (có report); `rename` thêm `+<userID>` vào email và vẫn
giữ mật khẩu/hash. Importer normalize email lowercase/trim trước khi kiểm tra.
Không có ghi đè half-way: toàn bộ transaction rollback nếu lỗi.

## 6. Settings

- Bundle có `settings.json` thì importer tự đọc; truyền thêm
  `--settings-json` khi bundle đã có file này sẽ bị từ chối.
- V3Board: file xuất từ `config/v2board.php`; Xboard: bảng `v2_settings`.
- Các khóa đã có mapping: `server_token` (node_key), SMTP, payment, Telegram,
  `app_name`, `app_url`, `subscribe_url`, captcha, invite/commission, theme...
- GoBoard không ghi đè setting đã được admin sửa hoặc secret mới nếu key đó
  không có trong `settings.json`. Setting không hợp lệ được liệt kê trong report.
- Thiếu `settings.json` không chặn DB migration; report nhắc nhập lại các mục
  chính (node key, SMTP, thanh toán, Telegram, domain/subscribe).

## 7. Hậu kiểm

Sau khi commit, lệnh in:

- bảng `source count` → `target count` cho `v2_user`, `v2_plan`, `v2_order`,
  `v2_server*`, `v2_user_devices`, `v2_invite_code`, `v2_commission_log`,
  `v2_notice`, `v2_knowledge`, `v2_payment`, `v2_ticket`, `v2_server_external`;
- số GUID session đã import và số key settings đã nạp;
- danh sách cảnh báo/không hỗ trợ từ report;
- khối `compat` gợi ý. Khi session đã import, Redis fallback được comment sẵn;
  khi chưa import, prefix Redis được in để giữ khách cũ.

Chênh lệch row count có thể do bản ghi không hợp lệ/trùng bị bỏ qua, hoặc do
tài khoản admin tạo lúc cài; đối chiếu report trước khi kết luận.

## 8. Kiểm thử

```bash
cd backend
go vet ./...
go test -race -count=1 ./...
CGO_ENABLED=0 go build -trimpath -o ../goboard ./cmd/goboard
```

Test không ghi DB production. Các test quan trọng:

- bundle sai/thiếu checksum hoặc có file ngoài danh sách → bị từ chối;
- `ParseSessions` đọc đúng GUID PHP serialize, kể cả nhiều GUID;
- `legacy_guid` + token cũ xác thực được khi **không có Redis**
  (`TestLegacySessionFromDatabaseWithoutRedis`);
- policy email trùng, group_id JSON/CSV, external node mapping;
- Test importer thật (rollback khi email trùng, import session vào MySQL) chạy khi
  đặt `GOBOARD_IMPORT_TEST_ADMIN_DSN` trỏ tới một DB test tạm thời; test tự tạo và
  xóa database `goboard_import_it_*`. Không trỏ biến này vào production.
- `go test` dùng `GOBOARD_TEST_DSN` cho các test migration khác; CI dùng DB
  `goboard_test`. Không trỏ các biến test vào production.

## 9. Xử lý sự cố

| Hiện tượng | Cách xử lý |
|---|---|
| `SHA256 校验失败` | File bundle bị sửa/hỏng. Tạo lại bundle; không bypass checksum. |
| `无法创建临时导入库` | User MySQL thiếu `CREATE/DROP`. Cấp grant `goboard\_import\_%` hoặc đặt `GOBOARD_IMPORT_ADMIN_DSN`. |
| `DB đích chưa trống` | Importer không merge ID. Dùng DB mới, hoặc backup rồi tạo DB trống. |
| `thiếu sessions.json` | Không chặn DB. Import bổ sung session/Redis nếu muốn giữ App cũ, hoặc dùng Redis fallback. |
| App cũ vẫn đăng xuất | Kiểm tra `legacy_sessions: true`, `v2board_api: true`, cột `session.legacy_guid`, token có GUID khớp và chưa hết hạn. Nếu chưa import session, kiểm tra Redis DB/prefix. |
| Redis cũ đã tắt, muốn bỏ fallback | Xóa `legacy_session_prefixes` khỏi config; giữ `legacy_sessions: true` để dùng session DB. |
| External node không thấy | Xem `$GOBOARD_BACKUP_DIR/import-reports/unmapped_external_nodes.json`, sửa tay trong Admin. |
| Temp DB còn sót | `SHOW DATABASES LIKE 'goboard_import_%';` rồi `DROP DATABASE` sau khi chắc chắn không có import chạy. |

## 10. Kiểm tra App cũ sau chuyển đổi

1. Không import lại subscription; token/uuid giữ từ DB.
2. Mở App cũ (không đăng nhập lại) và gọi `/api/v1/user/info`.
3. Tải subscription.
4. Thử `/api/v1/client/subscribe` nếu còn link cũ.
5. Chỉ sau khi PASS mới trỏ DNS và tắt Redis cũ.
6. Xóa `USER_SESSIONS_*` cũ hoặc Redis cũ sau khi xác nhận không còn client
   legacy chỉ dùng Redis fallback.
