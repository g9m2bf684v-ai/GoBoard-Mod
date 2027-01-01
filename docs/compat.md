# Tương thích V2Board / V3Board (`compat`)

GoBoard-Mod đọc thêm một file YAML nhỏ để bật các lớp tương thích khi chuyển đổi từ
V2Board/V3Board. Mặc định **tất cả đều tắt**; khi không có file hoặc thiếu khối
`compat:` thì GoBoard chạy như cũ và không cần Redis.

Đường dẫn file: `GOBOARD_CONFIG` nếu được đặt, ngược lại `/etc/goboard/config.yaml`.
Các cấu hình còn lại (`GOBOARD_DSN`, `GOBOARD_JWT_SECRET`, `GOBOARD_WEB_DIR`, ...)
vẫn nằm trong `/etc/goboard/goboard.env`. Mẫu đầy đủ ở [`config.yaml`](../config.yaml).


## Bật/tắt bằng biến môi trường

Không cần tạo `config.yaml`; có thể thêm các dòng `KEY=value` vào
`/etc/goboard/goboard.env` rồi restart `goboard`:

```sh
GOBOARD_COMPAT_V2BOARD_API=true
GOBOARD_COMPAT_LEGACY_SUBSCRIBE=true
GOBOARD_COMPAT_LEGACY_CALLBACK=true
GOBOARD_COMPAT_V3BOARD_MIGRATION=true
GOBOARD_COMPAT_LEGACY_SESSIONS=true

# Chỉ khi còn dùng Redis fallback (chưa import session):
# GOBOARD_COMPAT_LEGACY_SESSION_DB=1
# GOBOARD_COMPAT_LEGACY_SESSION_PREFIXES=v2board_database_v2board_cache:
# GOBOARD_REDIS_ADDR=127.0.0.1:6379
# GOBOARD_REDIS_PASSWORD=
```

- Biến môi trường **ưu tiên hơn** `config.yaml`.
- Các giá trị `true/false` chấp nhận `true/false/1/0`; biến rỗng được bỏ qua.
- `GOBOARD_COMPAT_LEGACY_SESSION_PREFIXES` nhận nhiều prefix cách nhau bởi dấu phẩy;
  đặt rỗng để xoá prefix và tắt Redis fallback.
- `/etc/goboard/goboard.env` là `EnvironmentFile` của systemd, chỉ nhận `KEY=value`;
  **không dán khối YAML `compat:`/`redis:` vào file này**. Nếu dùng YAML, đặt ở
  `/etc/goboard/config.yaml` hoặc `GOBOARD_CONFIG`.
- Mọi thay đổi cần restart service mới có hiệu lực.

## 7 cờ

| Cờ | Mặc định | Ý nghĩa |
|---|---|---|
| `v2board_api` | `false` | Mount `/api/v1/passport/*`, `/api/v1/guest/comm/config`, `/api/v1/user/*`, `/api/v1/admin/*` cho App/panel cũ. |
| `legacy_subscribe` | `false` | Giữ `/api/v1/client/subscribe?token=...`. |
| `legacy_callback` | `false` | Giữ `/api/v1/guest/payment/notify/:method/:uuid` và `/api/v1/guest/telegram/webhook`. |
| `v3board_migration` | `false` | Không chạy bước dọn thiết bị cũ ngay lúc khởi động; giữ trạng thái online/idle trong `v2_user_devices`. |
| `legacy_sessions` | `false` | Chấp nhận `auth_data` cũ của V2Board/V3Board/Xboard. GoBoard tra `legacy_guid` trong bảng `session` trước; Redis chỉ là fallback khi chưa import session. |
| `legacy_session_db` | `1` | Redis DB của Laravel cache (`REDIS_CACHE_DB`), dùng cho fallback. |
| `legacy_session_prefixes` | `[]` | Prefix trước `USER_SESSIONS_`, ví dụ `v2board_database_v2board_cache:`. Cũng chấp nhận prefix đầy đủ kết thúc bằng `USER_SESSIONS_`. Có thể bỏ trống khi phiên đã import vào bảng `session`. |

Redis chỉ được kết nối khi `legacy_sessions: true` **và** có
`legacy_session_prefixes`. Kết nối là **read-only** (chỉ `GET`, `SCAN` và `PING` khi
khởi tạo). Nếu Redis không kết nối được, GoBoard ghi cảnh báo và vẫn khởi động; JWT
mới và các phiên đã import vẫn hoạt động bình thường.

`goboard import` có thể copy `USER_SESSIONS_*` (từ bundle, `sessions.json` hoặc Redis
đọc trực tiếp) vào bảng `session`. Mỗi GUID cũ được lưu ở cột `legacy_guid`; token App
cũ được xác thực bằng GUID này nên **không cần Redis V2Board/V3Board/Xboard còn sống**.
Xem [migrate-v3board.md](migrate-v3board.md). Khi chưa import session, giữ Redis và cấu
hình `legacy_session_db`/`legacy_session_prefixes` làm lớp dự phòng.

`legacy_sessions` chỉ có tác dụng khi `v2board_api: true` (các route legacy được mount);
các route native của GoBoard luôn yêu cầu JWT GoBoard. Tương tự, `legacy_subscribe` và
`legacy_callback` hoạt động độc lập với `v2board_api`.

## Xác thực

1. Compat ưu tiên JWT của GoBoard (user/admin/staff theo đúng audience và bảng `session`).
2. Nếu token không phải JWT GoBoard và `legacy_sessions: true`, GoBoard giải mã JWT
   `auth_data` cũ (`{"id": ..., "session": ...}`), rồi tra
   `session.user_id = id AND session.legacy_guid = <GUID trong auth_data>` với `expires_at` còn hạn.
   Nếu tìm thấy, token cũ được chấp nhận ngay cả khi Redis đã tắt.
3. Nếu bảng `session` không có GUID, GoBoard chỉ thử
   `<prefix>USER_SESSIONS_<id>` trong Redis khi `legacy_session_prefixes` được cấu
   hình. Nếu Redis lỗi hoặc không tìm thấy, request bị coi là chưa đăng nhập.
4. Token cũ không được tin chỉ vì payload: GUID phải trùng bản ghi trong DB (hoặc
   Redis fallback). Nếu `APP_KEY` cũ được đặt trùng `GOBOARD_JWT_SECRET`, chữ ký JWT
   cũng được kiểm tra.
5. Route `/api/v1/admin/*` luôn yêu cầu GoBoard Admin JWT hoặc tài khoản có `is_admin`;
   token Staff/người dùng thường không thể dùng route legacy để vượt quyền.

## API tương thích đã có

- `POST /api/v1/passport/auth/login`, `register`, `forget`
- `POST /api/v1/passport/comm/sendEmailVerify`, `pv`
- `GET /api/v1/guest/comm/config`, `GET /api/v1/user/comm/config`
- `user`: `info`, `getSubscribe`, `getStat`, `checkLogin`, `changePassword`, `update`,
  `plan/fetch`, `notice/fetch`, `knowledge/fetch`, `knowledge/getCategory`,
  `invite/fetch`, `coupon/check`, `order/fetch`, `order/detail`,
  `order/getPaymentMethod`, `order/save`, `order/checkout`, `order/check`,
  `order/cancel`, `getQuickLoginUrl`,
  `getActiveSession`, `removeActiveSession`, `unbindTelegram`, `telegram/getBotInfo`
- `admin`: `user/fetch`, `user/getUserInfoById`, `plan/fetch`, `order/fetch`,
  `payment/fetch`

Chi tiết mapping response cho App Nextin (XiaoV2Board), đặc biệt `plan.transfer_enable`,
`plan.content`, `notice.tags`, trạng thái đơn, `coupon/check`, `order/detail`,
`getPaymentMethod` và `order/checkout` cho đơn free/balance: xem
[xiaov2board-api.md](xiaov2board-api.md).

Các endpoint cũ khác chưa được ánh xạ sẽ trả 404; App vẫn có thể dùng
`/api/v1/client/subscribe` khi bật `legacy_subscribe`.

## Giới hạn

- Chưa port toàn bộ API cũ: các endpoint không có trong danh sách trên sẽ trả 404.
  `admin` hiện là các thao tác đọc (user/plan/order/payment); chưa có `user/update`,
  `plan/save`, `config/save`... của panel cũ.
- Phiên đã import nằm trong bảng `session` và có thể bị GoBoard thu hồi (đăng xuất,
  đổi mật khẩu, khoá tài khoản, xoá trong Admin). Redis fallback vẫn read-only; GoBoard
  không xoá key `USER_SESSIONS_*` của panel cũ. Sau khi import session, nên tắt Redis cũ
  khi đã kiểm tra App cũ hoạt động.
- Session GUID cũ có TTL còn lại được giữ; GUID không có hạn (`PTTL=-1`) nhận TTL dài
  30 ngày để tránh tồn tại vĩnh viễn. Có thể import bổ sung `sessions.json` sau.
- `getQuickLoginUrl`/`getActiveSession`/`removeActiveSession` quản lý được phiên đã
  import. Phiên chỉ đọc từ Redis (chưa import, `legacy_session_guid` không có trong DB)
  vẫn cần được quản lý ở phía panel cũ.
- `server/fetch` (danh sách node theo cấu trúc cũ) chưa được port; App nên tiếp tục
  dùng `subscribe_url` từ `getSubscribe` hoặc link subscribe cũ.
- API legacy được mount ở root `/api/v1`. Nếu chạy dưới subpath (ví dụ `/custom`), dùng
  reverse proxy strip prefix và đặt `SiteURL` có path; `subscribe_url` sẽ giữ đúng path.
- Tạo tài khoản/quên mật khẩu qua App cũ dùng mã email 8 chữ số của GoBoard (V2Board cũ
  dùng 6 chữ số). Nếu App kiểm tra độ dài mã, hãy dùng trang web GoBoard cho bước này.
