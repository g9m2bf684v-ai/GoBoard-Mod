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
  "last_checked_at": "2026-12-31T12:00:00Z",
  "last_error": "URL 测速失败: ..."
}
```

`status` is one of `online`, `retrying`, `offline` (alarm) or `error`
(configuration error). Immediate checks use the existing
`POST /external-nodes/:id/health` route; `POST /external-nodes/:id/health-check`
is an alias for compatibility. Manual DDNS sync uses `/sync` (alias
`/doh-sync`).

The existing `GET /external-nodes` response keeps its old fields and adds
`health_next_retry_at`; the tab continues to use it for editing. Other
backward-compatible additions are the nullable DB column in migration `00079`
and the 15-second default for newly inserted nodes in migration `00080`.
