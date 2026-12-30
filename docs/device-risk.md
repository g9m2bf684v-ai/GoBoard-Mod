# 设备、风控与订单来源（2B）

设备、风控与订单来源行为。2C 已接入管理端设备/风控 UI、Staff 设备页和用户设备页。

## 设备管理

设备表是 `v2_user_devices`，会话关联表是 `v2_user_device_sessions`。浏览器 Web 面板
登录不登记设备，避免用户被自己的设备管理页挡住；只有代理客户端/App（或上报了
`X-Device-Id` / 查询参数 `device_id` 等显式标识）才占名额。

- 每个用户的有效设备数来自 `user.device_limit`，为空时回退套餐的 `device_limit`；
  旧 `cooldown_until` 仍会被计入，但 1.0.63+ 不再写入新的冷却。
- 超出名额的新设备拉订阅时只收到 8 条不可连接的提示节点，不会得到真实节点或用户 UUID。
- 在设备管理页踢出设备会立即释放名额、清空 `cooldown_until`，并注销该设备在 MySQL
  `session` 表中的全部会话；用户自己删除设备记为主动退出，管理员踢出记为被踢出。
- 每小时的清理任务释放两类设备：登录会话已过期的设备，以及 24 小时没有订阅请求、
  且没有 `session_id` 的订阅设备。节点仍在上报该用户在线 IP 时空闲清理不会释放，
  避免正在使用 VPN、但暂时没有刷新订阅的设备被误判为空闲。因空闲/会话过期释放的
  设备可凭有效订阅令牌自动恢复（名额足够时）；用户主动退出和管理员踢出的设备仍需
  重新登录。节点侧 `alive_ip` 的内存 TTL 为 5 分钟（或两倍上报间隔），只影响
  在线 IP 统计，不等同于设备名额的 24 小时空闲窗口。
- 登录始终成功，超限只会让后续订阅按提示节点处理；用户可在旧设备或 Web 上踢掉旧设备。
- `X-Device-Id` / `X-Device-Name` / `X-Platform` 等显式字段会写入设备行。没有显式 ID
  时使用 `md5(设备名|UA|IP)`，与客户端上报方式一致的设备才能稳定识别。
- 平台解析包含 macOS（使用 `deviceua` 的 UA 规则），界面展示的 `platform` 为
  `macos`/`ios`/`windows`/`android`/`linux` 等。
- 空闲窗口可用环境变量 `GOBOARD_DEVICE_IDLE_TTL` 覆盖（Go duration，例如 `12h`；
  纯数字按秒），不设置时为 24 小时。
- 用户订阅接口同时返回原始 `device_limit` 与已计算的 `effective_device_limit`；
  管理端用户列表/详情也用 `effective_device_limit` 展示。原始字段仍保留给编辑表单，
  以兼容旧 API。

### 设备配额（Panel）与在线 IP（Node）是两个独立机制

| | 设备配额（Panel） | 在线 IP（Node） |
|---|---|---|
| 存储/计数 | `v2_user_devices` 行，按 `X-Device-Id`/`?device_id=`；无显式 ID 时用 `md5(device_name\|UA\|IP)` | `online.Tracker` 的 RAM，按 `(user, addr)`，同 IP 跨节点去重，IPv4/IPv6 分开 |
| 执行点 | 拉订阅时 `CheckSubscription`；超限只下发 8 条提示节点 | 节点收到 `device_limit` 后按 `alive_ip` 限制；默认 `disable_node_device_limit=true` 时不执行 |
| 释放/TTL | 用户/管理员踢出，或每小时 `SweepIdle`（默认 24 小时） | 节点上报 TTL，默认 `max(5 分钟, 2 × pushInterval)`；重启/多进程不共享；空闲窗口不是 5 分钟 |
| UI 标签 | `device_limit` / `effective_device_limit`，设备配额 | `online_devices` 是当前在线 IP 数；设置项只控制是否把在线 IP 上限下发给节点 |

关闭 `disable_node_device_limit` 只是恢复节点按在线 IP 上限执行，**不会关闭面板的
设备配额**。反之，面板踢出设备也不会切断节点上已经建立的代理连接。

用户接口：

```
GET    /api/v1/user/devices
DELETE /api/v1/user/devices/:id
```

管理端接口（后续 Staff 复用同一服务层，`invite_user_id`/目标用户隔离由 Staff 鉴权接入）：

```
GET    /api/v1/admin/users/:id/devices
DELETE /api/v1/admin/users/:id/devices/:device
DELETE /api/v1/admin/users/:id/devices
```

`device.Service` 还提供 `ListForStaff` / `KickForStaff`，以目标用户
`inviter_id = staffID` 作为硬条件，2C 可在 Staff API 层直接调用。

## 风控中心

### 运行时

`IPBlacklistMiddleware` 在路由最外层运行。黑名单匹配器是内存 `atomic.Pointer`，
每 5 秒从 `v2_ip_blacklist` 同步；手动加/删会立即重新加载。默认拦截返回**空 403**，
设置 `block_status_code = 444` 时直接关闭连接。

- 内网/回环地址、`ip_allowlist`、Node API 路径（`/node/`、`/api/v1/server/`、
  `/api/v2/server/`）以及有有效 Admin/Staff 会话的 IP 不受拦截。
- 客户端 IP 使用目标应用已按 `GOBOARD_TRUSTED_PROXIES` 解析的 Gin ClientIP；
  风险中间件不直接读取 `X-Forwarded-For` 或 `CF-Connecting-IP`。
- 被拦请求的次数先落到有界内存计数，再批量写回 `v2_ip_blacklist.hit_count`。
- 自动封禁计数是有界内存桶（默认 20000 个 IP、每个 IP 最多 128 个用户），窗口
  由设置控制；重启后计数清空，但封禁行保留在 MySQL。
- 管理员删除黑名单项时清空该 IP/CIDR 的 RAM 计数。手动添加的单项和 CIDR 都受支持。

### 自动封禁

- 订阅接口：空 UA 或不在 `common_user_agents` 中的非浏览器 UA，在窗口内覆盖 5 个
  不同用户时自动封禁（默认开启，阈值/窗口可改）。
- 登录扫描：同一 IP 在窗口内登录 5 个不同已存在账号时自动封禁。**默认关闭**，需管理员
  在 `risk.login_scan_enabled` 中开启。
- 触发封禁的当前请求会先计入一次 `hit_count`；订阅接口触发时当前请求直接返回拦截。
- 自动封禁默认永久，可通过 `auto_ban_seconds` 设置自动过期时间。

### 活动记录与归属地

`v2_risk_activity` 按「用户 + 事件 + IP + UA + 小时」聚合登录和订阅事件，保存截断到
255 字符的原始 UA、IP 归属地、次数和首末时间。归属地来自内嵌的 ip2region v4/v6
离线库（`internal/geoip`），不访问外部网络。活动按小时清理超过保留天数的记录。

管理端接口：

```
GET    /api/v1/admin/risk/blacklist?page=1&page_size=20
POST   /api/v1/admin/risk/blacklist        {"ip":"203.0.113.0/24","reason":"..."}
DELETE /api/v1/admin/risk/blacklist/:id
GET    /api/v1/admin/risk/activities?page=1&page_size=20&user_id=&event=&ip=
```

配置通过通用设置接口更新，组名为 `risk`：

```
PUT /api/v1/admin/settings/risk
{"enabled":true,"block_status_code":403,"auto_ban_enabled":true,
 "auto_ban_threshold":5,"auto_ban_window_seconds":86400,
 "login_scan_enabled":false,"login_scan_threshold":5,
 "login_scan_window_seconds":600,"auto_ban_seconds":0,
 "common_user_agents":["clash","mihomo","sing-box"],
 "ip_allowlist":[],"activity_enabled":true,"activity_retention_days":30}
```

## 公开 ID

`user.pubid` 是随机 31 位正整数，唯一索引。User API 的 `id`/`pubid` 使用它，Admin
继续使用内部 `user.id`；Staff 层可以用 `Accounts.ResolveUserID` 将 public ID 解析到
内部 ID，同时保留没有 public ID 时的旧数字 ID 回退。服务启动时补全历史用户，新用户
在创建时立即生成。

`display_name` 当前由套餐名称映射，出现在用户 profile 和订阅状态接口中。

## 订单

- 升级折抵使用 `Surplus = min(old surplus, payable)`，`SurplusCredit` 恒为 0；旧套餐
  剩余价值不再退回余额，API 固定返回 `refund_amount: 0`。
- 创建新订单时，旧 `pending` 订单在同一个事务中按 `FOR UPDATE` 锁定并取消，释放其
  临时余额和优惠券次数；`processing` 订单仍然阻止新订单。
- `orders.source` 保存下单入口（`web:域名`、`web` 或 `client`），`orders.raw_ua` 保存
  截断到 255 的原始 UA。
- 订单保存后，Orders 在事务提交后以独立 goroutine（10 秒超时）调用 Telegram 管理员
  通知；通知包含订单号、用户、套餐/周期、金额、来源和 Raw UA。Telegram 未启用或
  `telegram.order_notify_enabled=false` 时不发送。通知失败只记日志，不影响订单。

## 迁移

2B 使用 `00060_devices.sql` 到 `00065_order_origin.sql` 六个 goose 迁移，接在
`00059_v2node.sql` 之后。每个文件只有一条 DDL（表使用 `CREATE TABLE IF NOT EXISTS`），
这样目标迁移器的单语句重试判断（`alreadyApplied`）可以安全处理中断后重跑；只做新增
表和新增列，不修改 2A 已有表结构或数据。
