# External node bulk operations

All bulk endpoints are admin-only (`POST /api/v1/admin/external-nodes/...`). They
require `ids` with 1..1000 unique external-node IDs. The seven DDNS/health
operations run in one transaction, reject any missing ID, and invalidate the
external-node snapshot cache only after the commit succeeds.

| Action | Endpoint | Payload |
|---|---|---|
| Enable/disable Cloudflare DDNS | `POST /batch-ddns` | `ddns_enabled` accepts `true/false` or `1/0`; enabling validates DDNS domain, source domain and a Cloudflare token or update URL for every node |
| DDNS sync interval (minutes) | `POST /batch-interval` | `ddns_interval` 1..525600 |
| IPv4/IPv6 record type | `POST /batch-record-type` | `ddns_record_type` = `v4`, `v6`, `both` |
| Health-check interval (seconds) | `POST /batch-interval` | `health_interval` (alias `ddns_check_interval`) 15..3600 |
| Probe method | `POST /batch-health-mode` | `health_mode` (alias `ddns_health_mode`) = `url`, `icmp`, `tcp`; `url_test` and `http` normalize to `url` |
| DoH / Update URL | `POST /batch-doh` | Optional `proxy_dns_url` (alias `proxy_dns_server`), `doh_conf_url`, `ddns_update_url`; omitted fields are unchanged, empty strings clear them |
| Cloudflare credentials | `POST /batch-cf` | `cf_api_token`, `cf_zone_id`, `cf_api_token_clear`; empty token without the clear flag keeps each node's token, empty zone keeps each node's zone |

The existing `batch-sync-doh`, `batch-proxy`, `batch-show`, `batch-group`,
`batch-groups` and `batch-delete` endpoints are unchanged. `batch-proxy` now
accepts the same multi-line proxy pool as the single-node editor; an empty value
clears the pool. Saving it invalidates that pool's subscription cache and the
per-node round-robin state.

## Safety rules

- New/modified URLs must be valid HTTPS URLs and may not be `localhost` or a
  private IP literal. Runtime DoH/update calls still perform the full DNS-based
  SSRF check. Existing per-node `allow_private` settings remain usable through
  the single-node editor.
- Cloudflare tokens are only written, never returned in a response or log.
  `cf_api_token_clear` is the only way to empty an existing token.
- The frontend uses one responsive modal per action with Apply/Cancel; fields
  use the shared mobile sheet form and the action menu scrolls on small screens.
