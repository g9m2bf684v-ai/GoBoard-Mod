# Tương thích API XiaoV2Board / Nextin (iOS)

Lớp `internal/api/legacy` cung cấp `/api/v1/*` để App Nextin dùng backend
GoBoard-Mod mà không sửa code App. Các endpoint chỉ được mount khi
`compat.v2board_api: true`; `/api/v1/client/subscribe` do
`compat.legacy_subscribe: true` bật; webhook do `compat.legacy_callback: true`.

## 1. Bật cấu hình

Cách nhanh: thêm vào `/etc/goboard/goboard.env` rồi restart `goboard`:

```sh
GOBOARD_COMPAT_V2BOARD_API=true
GOBOARD_COMPAT_LEGACY_SUBSCRIBE=true
GOBOARD_COMPAT_LEGACY_CALLBACK=true
GOBOARD_COMPAT_V3BOARD_MIGRATION=true
GOBOARD_COMPAT_LEGACY_SESSIONS=true
```

Nếu chưa import session vào bảng `session`, thêm Redis fallback:

```sh
GOBOARD_COMPAT_LEGACY_SESSION_DB=1
GOBOARD_COMPAT_LEGACY_SESSION_PREFIXES=v2board_database_v2board_cache:
GOBOARD_REDIS_ADDR=127.0.0.1:6379
GOBOARD_REDIS_PASSWORD=''
```

`legacy_session_prefixes` nhận nhiều prefix cách nhau bằng dấu phẩy. Có thể dùng
prefix Laravel cache (`v2board_database_v2board_cache:`) hoặc prefix đầy đủ kết thúc
bằng `USER_SESSIONS_`. Sau khi đã import session, để trống prefix để GoBoard không mở
kết nối Redis.

Có thể dùng YAML `/etc/goboard/config.yaml`; biến môi trường `GOBOARD_COMPAT_*` ưu tiên
hơn file. Restart service sau khi đổi.

## 2. Xác thực

- App lưu `data.auth_data` sau login và gửi thẳng:
  `Authorization: <auth_data>` (không bắt buộc `Bearer `).
- GoBoard chấp nhận cả JWT GoBoard và token cũ V2Board/V3Board (`{"id","session"}`) khi
  `legacy_sessions: true`. Token cũ tra `session.legacy_guid` trong DB trước, rồi mới
  Redis fallback.
- Không có token/hết hạn: các route user trả **HTTP 403** (`未登录或登陆已过期`), đúng
  mã App dùng để xoá phiên local.
- RBAC được giữ nguyên: route admin yêu cầu Admin JWT/tài khoản `is_admin`; token
  user/staff không thể dùng route legacy để vượt quyền. Host admin vẫn bị kiểm tra.

## 3. Các điểm mapping quan trọng

| Trường | Cách trả |
|---|---|
| `user.info.transfer_enable` | Byte (GoBoard) |
| `plan.transfer_enable` | **GB** (giống V2Board; GoBoard lưu byte) |
| `plan.content` | **JSON string** mảng feature. Description đã là JSON hợp lệ thì giữ nguyên; Markdown được bọc thành `[{"feature":"...","support":true}]`; rỗng → `[]` |
| `plan.month_price...`, `plan.week_price` | Giá theo đơn vị tiền GoBoard (cent) |
| `notice.tags` | Luôn là JSON array. Thông báo không có tag được trả `["iOS"]` để Nextin hiển thị; tag rõ ràng được giữ nguyên |
| `getSubscribe.subscribe_url` | Khi `legacy_subscribe` bật: `<SiteURL>/api/v1/client/subscribe?token=...` |
| `getSubscribe.plan` | Object plan đầy đủ (id/name/giá/content/transfer GB) |
| `order.status` | 0 = pending/processing, 1 = completed, 2 = cancelled/surplused |
| `order.discount_amount` | `coupon_discount + user_discount` (GoBoard lưu tách hai cột) |
| `order.cycle` | `week_price`, `month_price`, `quarter_price`, `half_year_price`, `year_price`, `two_year_price`, `three_year_price`, `onetime_price` |
| `order/fetch` | Sắp theo `created_at DESC`, `id DESC`; App lấy `data.first` |
| `coupon/check` | Trả coupon V2Board (`type` 1=tiền, 2=%; `limit_plan_ids`/`limit_period` là array string) |
| `getPaymentMethod.handling_fee_percent` | **String** 2 chữ số thập phân (ví dụ `"0.00"`), giống V2Board |
| `getPaymentMethod.payment` | Tên gateway cũ: `EPay`, `AlipayF2F`, `BTCPay`, `CoinPayments`, `MGate` |
| `order/checkout` free/balance | Order GoBoard đã ở `processing` (do balance/0đ): trả `{type:-1,data:true}`; App poll `order/fetch` |

### Luồng đơn hàng và balance

GoBoard áp dụng số dư ngay lúc `order/save` (giống V2Board): nếu số dư/优惠 đủ, order vào
`processing` và tự mở; nếu còn thiếu, App thanh toán phần còn lại bằng payment method.
Vì vậy `order/checkout`:

- order `completed`/`processing`: trả thành công ngay, không đòi `method` hay payment link;
- order `pending`, tổng tiền > 0: kiểm tra method, tạo payment link như bình thường;
- order `cancelled`/`surplused`: báo lỗi.

## 4. 13 endpoint chính

| Method | Path | Ghi chú |
|---|---|---|
| POST | `/api/v1/passport/auth/login` | body JSON `{email,password}`; data gồm `token`, `auth_data` |
| GET | `/api/v1/user/info` | email, uuid, transfer_enable (byte), balance, plan_id, avatar_url… |
| GET | `/api/v1/user/plan/fetch` | danh sách plan; content là JSON string, transfer GB |
| GET | `/api/v1/user/notice/fetch` | data + total; tags array |
| GET | `/api/v1/user/getSubscribe` | plan, token, expired_at, u/d, subscribe_url… |
| POST | `/api/v1/user/coupon/check` | body JSON `{code,plan_id}`; lỗi trả `message` |
| GET | `/api/v1/user/getStat` | `[pendingOrders, openTickets, invitees]`; App dùng phần tử đầu |
| GET | `/api/v1/user/order/fetch` | lấy đơn mới nhất trước |
| POST | `/api/v1/user/order/cancel?trade_no=...` | tham số ở query; bỏ qua nếu JSON body rỗng |
| POST | `/api/v1/user/order/save?plan_id=...&period=...&coupon_code=...` | tham số ở query; trả `{"data":"trade_no"}` |
| GET | `/api/v1/user/order/detail?trade_no=...` | trade_no/total_amount/handling_amount/discount_amount/status/cycle/created_at/plan |
| GET | `/api/v1/user/order/getPaymentMethod` | danh sách method đang bật |
| POST | `/api/v1/user/order/checkout` | body JSON `{trade_no,method}` |
| GET | `/api/v1/client/subscribe?token=...` | bật bởi `legacy_subscribe` |

Ngoài ra còn có `checkLogin`, `changePassword`, `update`, `order/check`, `invite/fetch`,
`getActiveSession`, `removeActiveSession`, `getQuickLoginUrl`, `unbindTelegram`, v.v.

## 5. Test nhanh bằng curl

Giả sử panel ở `https://panel.example.com`, đã bật các cờ ở trên.

```sh
BASE=https://panel.example.com

# 1) Login -> auth_data
LOGIN=$(curl -sS -X POST "$BASE/api/v1/passport/auth/login" \
  -H 'Content-Type: application/json' \
  -d '{"email":"user@example.com","password":"secret"}')
AUTH=$(printf '%s' "$LOGIN" | jq -r '.data.auth_data')
echo "$LOGIN" | jq

# 2) Không có token phải là 403
curl -sS -o /dev/null -w '%{http_code}\n' "$BASE/api/v1/user/info"

# 3) Info / plan / notice / subscribe
curl -sS "$BASE/api/v1/user/info" -H "Authorization: $AUTH" | jq
curl -sS "$BASE/api/v1/user/plan/fetch" -H "Authorization: $AUTH" | jq
curl -sS "$BASE/api/v1/user/notice/fetch" -H "Authorization: $AUTH" | jq
curl -sS "$BASE/api/v1/user/getSubscribe" -H "Authorization: $AUTH" | jq '.data | {plan_id,token,expired_at,subscribe_url,plan}'

# 4) Coupon check
curl -sS -X POST "$BASE/api/v1/user/coupon/check" \
  -H "Authorization: $AUTH" -H 'Content-Type: application/json' \
  -d '{"code":"SPRING2026","plan_id":3}' | jq

# 5) getStat -> order/fetch
curl -sS "$BASE/api/v1/user/getStat" -H "Authorization: $AUTH" | jq
curl -sS "$BASE/api/v1/user/order/fetch" -H "Authorization: $AUTH" | jq '.data'

# 6) Hủy đơn cũ (query string, dù header JSON)
curl -sS -X POST "$BASE/api/v1/user/order/cancel?trade_no=T202603300001" \
  -H "Authorization: $AUTH" -H 'Content-Type: application/json' -d '{}' | jq

# 7) Tạo đơn (query string; App gửi Content-Type JSON nhưng tham số ở query)
curl -sS -X POST "$BASE/api/v1/user/order/save?plan_id=3&period=month_price" \
  -H "Authorization: $AUTH" -H 'Content-Type: application/json' -d '{}' | jq
# -> lấy .data làm TRADE

TRADE=...

# 8) Phương thức thanh toán + chi tiết đơn
curl -sS "$BASE/api/v1/user/order/getPaymentMethod" -H "Authorization: $AUTH" | jq
curl -sS "$BASE/api/v1/user/order/detail?trade_no=$TRADE" -H "Authorization: $AUTH" | jq

# 9) Checkout (method lấy từ getPaymentMethod; với đơn free/balance method có thể bỏ qua)
curl -sS -X POST "$BASE/api/v1/user/order/checkout" \
  -H "Authorization: $AUTH" -H 'Content-Type: application/json' \
  -d "{\"trade_no\":\"$TRADE\",\"method\":1}" | jq

# 10) Poll trạng thái (App poll mỗi 2 giây)
curl -sS "$BASE/api/v1/user/order/fetch" -H "Authorization: $AUTH" | jq '.data[0]'

# 11) Subscription
SUB=$(curl -sS "$BASE/api/v1/user/getSubscribe" -H "Authorization: $AUTH" | jq -r '.data.subscribe_url')
curl -sS "$SUB" -H 'User-Agent: meta/nextin/1.4.2(242)'
```

Ghi chú:

- Cần `jq` để lấy `auth_data` trong ví dụ. Nếu không có, lấy tay từ JSON login.
- App gửi `Authorization: <auth_data>`; đừng thêm `Bearer` cũng được. GoBoard chấp
  nhận cả hai.
- Các endpoint POST có thể nhận `Content-Type: application/json` nhưng tham số nằm ở
  query string (`order/save`, `order/cancel`); parser của compat đọc cả query và JSON.
- `order/checkout` cho đơn đã dùng đủ balance trả `{"type":-1,"data":true}`; App tiếp
  tục poll `order/fetch` đến khi `status=1` (completed).
- `notice/fetch` chỉ hiện trên Nextin khi tags chứa `iOS`; thông báo không tag được
  trả `["iOS"]`. Muốn giới hạn Android, đặt tag `Android` tường minh.

## 6. Chạy dưới subpath (custom path)

GoBoard-Mod mount API ở root `/api/v1`. App Nextin có thể dùng base URL có path, ví dụ
`https://panel.example.com/custom`. Khi đó:

- đặt `SiteURL = https://panel.example.com/custom`;
- Nginx/Caddy strip prefix `/custom` → `http://127.0.0.1:8080`;
- `getSubscribe.subscribe_url` sẽ là
  `https://panel.example.com/custom/api/v1/client/subscribe?token=...`.

Ví dụ Nginx:

```nginx
location /custom/ {
    proxy_pass http://127.0.0.1:8080/;
    proxy_set_header Host $host;
    proxy_set_header X-Forwarded-Proto $scheme;
}
```

Không cần đổi router; proxy chịu trách nhiệm đưa `/custom/api/v1/*` về `/api/v1/*`.

## 7. Kiểm tra hồi quy

Các test handler/mapping nằm ở
[`internal/api/legacy/xiaov2board_test.go`](../backend/internal/api/legacy/xiaov2board_test.go)
và [`internal/api/legacy/routes_test.go`](../backend/internal/api/legacy/routes_test.go):

- plan transfer GB + content JSON;
- order status/discount/cycle/plan;
- notice tags iOS fallback;
- coupon mapping + coupon/check handler;
- order/checkout với order processing/free/balance;
- order/detail;
- order/fetch sort theo created_at;
- query string vẫn đọc được khi Content-Type JSON;
- route gating và 403 cho info/plan/notice/getSubscribe.

Chạy:

```bash
cd backend
go test ./internal/api/legacy
go test -race -count=1 ./...
go vet ./...
```
