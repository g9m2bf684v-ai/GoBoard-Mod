# DDNS health monitor

External nodes expose the **DDNS 健康监控** tab in the admin UI. It is a port of
the YouyiBoard monitor onto GoBoard's existing external-node worker, without
Redis.

## Probe behaviour

- The background scheduler runs every 15 seconds. Each node's configured
  `health_interval` (minimum 15 seconds, default 15) controls how often it is
  probed; the global scan interval also applies.
- Probe modes are URL test, ICMP and TCP (`health_mode=url|icmp|tcp`). URL
  probes use the node's own proxy configuration; missing proxy cores such as
  mihomo or sing-box are reported as a configuration error.
- DDNS nodes probe the last known IPv4 and IPv6 addresses **in parallel**. A
  node is online when either family succeeds. A partial failure does not
  trigger a DDNS change.
- A first failed probe sets `health_state=retrying`, increments
  `health_fail_count` and records `health_next_retry_at`. Two consecutive
  non-configuration failures trigger a synchronous DDNS/DoH update. A third
  failure raises the alarm (`health_state=alert`).
- Configuration errors (`config_error`) never trigger a DDNS update and clear
  the failure counter. This protects against a missing proxy core changing the
  node's public IP.
- Any successful probe resets the failure counter, alarm and next-retry time.

## Proxy pool

The external-node **代理地址** field accepts a multi-line pool: one direct proxy
or node link per line, and/or one subscription URL per line. Blank lines and
lines beginning with `#` are ignored, and exact duplicates are removed. A
subscription may return Clash YAML, a base64 list of node links, or plain-text
node links. For compatibility, an `http://`/`https://` entry with no path and no
query is treated as a direct HTTP proxy; add a path or query (for example
`/sub`) to mark an entry as a subscription URL.

- Parsed subscription nodes are cached in memory for 25 minutes and kept for up
  to 4 hours after that as a stale-if-error fallback.
- Each DDNS/DoH cycle round-robins to the next node that is not cooling down.
  A failing node is cooled down for 3, 6 and then 10 minutes on consecutive
  failures; one cycle tries at most 5 different nodes.
- When every node is cooling down, the one whose cooldown ends first is still
  tried, so the pool never gets stuck permanently.
- Saving a pool or clicking **测试代理** clears the subscription cache for that
  pool and forces a fresh subscription download.
- A subscription response is limited to 4 MiB with a 10-second timeout.
- `/external-nodes/test-proxy` additionally returns `total`, `healthy`,
  `failed`, `active_label` and up to 20 per-node `details`. Every label, source
  and error is masked before it is returned or logged; UUID, password and
  subscription token values are never included.
- The health-monitor API exposes the latest in-memory metadata as
  `active_proxy_index`, `active_proxy_label`, `proxy_pool_total` and
  `proxy_pool_healthy`.

## API

The admin endpoint returns the compact monitor view:

```http
GET /api/v1/admin/external-nodes/ddns-health?filter=all|online|alert
```

Each row includes:

```json
{
  "node_id": 1,
  "name": "hk-1",
  "ddns_domain": "hk1.example.com",
  "probe_type": "url",
  "ip_mode": "both",
  "ip_port": "203.0.113.4:443, [2001:db8::4]:443",
  "status": "retrying",
  "consecutive_failures": 1,
  "next_retry_at": "2026-12-31T12:00:15Z",
  "latency_ms": 0,
  "uptime_24h": 99.6,
  "heartbeats": [
    { "checked_at": "2026-12-31T12:00:00Z", "ok": false, "status": "retrying", "latency_ms": 0, "error": "URL 测速失败: ..." }
  ],
  "last_checked_at": "2026-12-31T12:00:00Z",
  "last_doh_sync_at": "2026-12-31T11:00:00Z",
  "last_error": "URL 测速失败: ...",
  "active_proxy_index": 1,
  "active_proxy_label": "trojan://***@hk01.example.com:443",
  "proxy_pool_total": 3,
  "proxy_pool_healthy": 2
}
```

`status` is one of `online`, `retrying`, `offline` (alarm) or `error`
(configuration error). `uptime_24h` is the percentage of successful probes
over the last 24 hours, excluding configuration errors. `heartbeats` contains
the latest 60 check rows (oldest first); the UI renders the latest 24 as a
sparkline.

Immediate checks use the existing `POST /external-nodes/:id/health` route;
`POST /external-nodes/:id/health-check` is an alias for compatibility. Manual
DDNS sync uses `/sync` (alias `/doh-sync`). The **变更历史** dialog calls:

```http
GET /api/v1/admin/external-nodes/:id/ddns-ip-history?limit=50
```

It returns the newest 50 IP changes (`limit` is clamped to 200), including
`record_type` (`A`/`AAAA`), `old_ip`, `new_ip`, `port`, `trigger_source`
(`manual`, `auto_health`, `schedule`) and `changed_at`.

The admin table has nine columns: node name/flags, IP:port, status, latency,
24h uptime, heartbeat bars, last check, last DoH sync and the three actions
(history, check now, sync DoH now). The table scrolls horizontally on mobile
through `overflow-x-auto` and `min-w-max`.

The existing `GET /external-nodes` response keeps its old fields and adds
`health_next_retry_at`; the node editing tab still uses it. Backward-compatible
schema additions are the nullable column in migration `00079`, the 15-second
default in migration `00080`, and the check/history tables in migrations
`00081` and `00082`. The hourly cleanup task removes checks older than 48 hours
and IP history older than 30 days.
