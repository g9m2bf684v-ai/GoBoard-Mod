# v2node node API

GoBoard keeps its existing soga node API and adds the gvboard-compatible v2node
API. A target `server` row carries the protocol (VMess, VLESS, Trojan,
Hysteria 2, TUIC, AnyTLS, Mieru, legacy Shadowsocks and Shadowsocks 2022). A `v2node_node` row marks that
the row may be served by v2node and stores its v2node-only TLS/listen settings.

## Admin API

All admin routes below are mounted under the normal secure admin path, for
example `/api/v1/admin`.

| Method | Path | Purpose |
|---|---|---|
| GET | `/v2node/nodes` | List servers enabled for v2node |
| GET | `/servers/:id/v2node` | Read node settings and the derived node token |
| PUT | `/servers/:id/v2node` | Enable/update v2node settings |
| DELETE | `/servers/:id/v2node` | Disable v2node for a node |
| GET | `/machines` | List machines |
| POST | `/machines` | Create a machine and return its one-time code |
| PUT | `/machines/:id` | Change name, nodes, log level, remark |
| POST | `/machines/:id/enroll` | Revoke old token and create a new code |
| POST | `/machines/:id/revoke` | Revoke the machine token |
| DELETE | `/machines/:id` | Delete a machine; its nodes remain v2node nodes |
| POST | `/machines/sort` | Save machine order |

`PUT /servers/:id/v2node` accepts:

```json
{
  "listen_ip": "0.0.0.0",
  "trusted_x_forwarded_for": ["10.0.0.0/8"],
  "cert_mode": "http",
  "cert_file": "",
  "key_file": "",
  "provider": "",
  "dns_env": "",
  "tls_cert": "",
  "tls_key": "",
  "reject_unknown_sni": false,
  "mtu": 1400,
  "server_port_range": "",
  "user_hint_is_mandatory": false,
  "audit_enable": false,
  "oxrift_routing": {
    "schema_version": 1,
    "outbounds": {"direct": {"protocol": "direct"}},
    "routing": {"default_outbound": "direct"}
  }
}
```

`cert_mode` accepts `http`, `dns`, `self`, `file`, `remote` and `none`. TLS
nodes default to `http` when it is omitted. `file` needs both file paths,
`dns` needs a provider, and `remote` needs certificate and key text. For Mieru,
MTU defaults to 1400 and must be 1280–1500. `audit_enable` is accepted; the
v2node audit endpoint serves the compatible rule/record contract described
below.

For v2node 1.4.0 (Oxrift v0.0.7), the three optional policy fields
`oxrift_routing`, `oxrift_multiplex` and `oxrift_tuic` are accepted as JSON
objects (never as strings containing JSON). Empty or `null` values are stored as
`NULL` and omitted from API responses. They are validated before saving:

- `oxrift_routing` must be a native Oxrift policy with `schema_version: 1` and
  only `schema_version`, `outbounds`, `routing`, `dns` and `geodata`. The panel
  rejects `outbound_groups`, `rule_providers`, `asn_file`, `asn`/`source_asn`,
  legacy Xray fields, local file paths and secret references. Supported
  outbounds are direct, reject, SOCKS5, HTTP, Shadowsocks, Trojan, VMess, VLESS,
  AnyTLS and Hysteria 2, with `server`/`port` required for proxy protocols.
  Routing outbound/sub-rule, DNS nameserver and `via` references, and a selector
  using both `users` and `user_ids` are checked. `geodata` only accepts URL
  sources.
- `oxrift_multiplex` is only accepted on ordinary VLESS/VMess nodes. Protocols
  must be non-empty and unique, and `max_streams_per_connection` must be 1–128.
- `oxrift_tuic` is only accepted on TUIC nodes and must be
  `{"brutal_mbps": <positive number>}`. Ordinary `congestion_control` remains a
  separate field.

Rejected policies return a `400` with a validation error; credentials are never
included in the error text or logs.

The response includes `node_token`. This is
`hex(HMAC-SHA256(GOBOARD node_key, decimal node_id))`, the same derivation as
the source gvboard. The `node_id` is the GoBoard `server.id`, not the soga
`server.node_id`.


## Admin UI

The admin **Machines** page (`/machines`) manages v2node machines and nodes:

- create/update/delete a machine, assign v2node-enabled servers and change log level/remark;
- create or re-enroll a machine and copy the one-time enrollment code; the enrollment
  dialog also renders a one-click install command from `server.node_install_script_url`
  and the configured user site URL (or the current origin);
- revoke a machine, which invalidates its token and enrollment state;
- move machines up/down (persisted `node_machine.sort`);
- enable a server for v2node, edit listen/certificate/DNS/MTU/port/audit settings, edit the Oxrift routing/multiplex/TUIC JSON policies and copy its `node_token`;
- disable a server's v2node settings; the API refuses while a machine still owns it;
- reorder enabled v2node nodes (persisted `v2node_node.sort`).

The admin server API remains the source for normal soga fields. The v2node page only
writes `v2node_node` rows and machine assignments, so a server can continue serving
soga while v2node is prepared.

`server.node_install_script_url` overrides the one-click install script. Empty values
and known legacy URLs (`wyx2685/v2node`, `gunzi-666/v2node`, `youyi-backen`) fall back
to the default `https://raw.githubusercontent.com/g9m2bf684v-ai/v2node/main/install.sh`.
The enrollment dialog renders the standard
`wget -N <script> && bash install.sh --panel <panel> --code <code>` command, using
the configured user site URL when present and otherwise the current browser origin.

The server detail modal (**节点详情 → 对接配置 → 服务端**) also offers `v2node`
next to GoBoardNode and soga. That panel generates the single-node install
command and a `config.json` equivalent:

```json
{
  "Log": { "Level": "warning", "Output": "", "Access": "none" },
  "Nodes": [
    {
      "ApiHost": "https://panel.example.com",
      "NodeID": 42,
      "NodeType": "v2node",
      "ApiKey": "<node_token>",
      "Timeout": 15
    }
  ]
}
```

`ApiHost` drops the soga `/node/` suffix, `NodeID` is the GoBoard `server.id`,
and `ApiKey` is the per-node v2node HMAC token (masked on screen, real value
when copied). `NodeType` is informational: the v2node client always sends
`node_type=v2node`, and the field is ignored by its config loader.

## Routes

`/api/v2/server/config` also carries the node's v2node route list, derived from
the same ordered GoBoard route rules used by soga:

- `block` rules become `block` / `block_ip` / `block_port`, with soga match
  prefixes converted to xray router syntax (`domain:`, `ip:`, `port:`);
- `dns` rules become `dns` actions for each configured DNS address;
- `proxy` rules become `route` / `route_ip` with an xray outbound JSON generated
  for SOCKS, HTTP, Shadowsocks, Trojan, VMess, VLESS and AnyTLS outbounds;
- `direct` rules are omitted because v2node's default outbound is direct.

Hysteria2 outbounds and port-only proxy rules are skipped rather than emitted
as an invalid core config. The audit rule endpoint remains the source for
v2node's `audit` rules; GoBoard route `block` rules are also mirrored into the
route list.

When configured, `/api/v2/server/config` also contains `oxrift_routing`,
`oxrift_multiplex` and `oxrift_tuic` at the top level. They are omitted when
unset, and the config `ETag` changes when any of them changes.

## Node API

| Method | Path |
|---|---|
| any | `/api/v1/server/UniProxy/user` |
| any | `/api/v1/server/UniProxy/push` |
| any | `/api/v1/server/UniProxy/alive` |
| any | `/api/v1/server/UniProxy/alivelist` |
| any | `/api/v1/server/UniProxy/config` |
| any | `/api/v2/server/config` |
| POST | `/api/v2/server/machine/enroll` |
| GET | `/api/v2/server/machine/config` |
| POST | `/api/v2/server/machine/node-errors` |
| GET | `/api/v1/server/UniProxy/audit` |
| POST | `/api/v1/server/UniProxy/audit` |

Node requests use `node_type=v2node`, `node_id=<server.id>` and a node token
(`X-Token` or `Authorization: Bearer`). Machine requests use the `gvm_`
credential in the Authorization header. Query `token` is accepted for node and
machine routes only when `server.allow_query_token` is on (default on for
compatibility; turn it off to require headers). The legacy shared `node_key` is accepted by v2node only while
`server.allow_legacy_shared_token` is on (default on for migration); per-node
and machine credentials always work. The soga node API continues to use the
shared `node_key`. Invalid credentials always return a bare 404.

`UniProxy/user` returns `{"users":[...]}` and supports
`X-Response-Format: msgpack`. It returns UUID for every protocol and adds
`username`/`password` for Mieru. The user ID is the GoBoard user ID because
GoBoard has one plan/subscription per user. ETag/304 is implemented for the
user list and both node/machine config endpoints; weak validators and value
lists are accepted.

`push` accepts the v2board map form:

```json
{"12": [1024, 2048], "13": [0, 4096]}
```

`push` is streamed and bounded: negative, fractional or out-of-`BIGINT`
values, oversized bodies and over-limit reports are rejected with `400`/`413`.
The alive list itself is capped at 256 IPs per user.

`alive` accepts the map form:

```json
{"12": ["1.2.3.4_7", "5.6.7.8_7"]}
```

Both config pull endpoints accept an optional `metrics` query parameter
containing the v2node host-metrics JSON object. GoBoard retains only `cpu`,
`mem_used`/`mem_total`, `disk_used`/`disk_total` and `uptime`, records them in
the online tracker and server-load history, and ignores malformed or oversized
values without failing the config request. Machine metrics apply to every node
assigned to that machine. The raw value is never logged.

`alivelist` returns the current distinct-IP count per user from GoBoard's
online tracker. Traffic and alive reports are written through GoBoard's
existing traffic and online services, so v2node and soga nodes share one
accounting path. GoBoard has no Redis and its traffic queue is at-most-once;
the v2node endpoint does not add a second accumulator.

### v2node audit

`GET /api/v1/server/UniProxy/audit` returns the rule set in the v2node shape
`{"rules":[{"id":12,"action":"block","match":["domain:bad.example"]}]}`. The
response carries an `ETag` and supports `If-None-Match` with `304`. GoBoard
admin audit rules may use `log`, `block` or `ban`; every applicable rule is
emitted with its own action. Soga's `/audit_rules` endpoint still receives
`block` rules only.

`POST /api/v1/server/UniProxy/audit` accepts
`{"records":[{"user_id":2,"rule_id":12,"action":"block","target":"bad.example:443","network":"tcp","ip":"1.2.3.4","count":3,"time":1700000000}]}`.
Records are validated against the node's users and its current rules, then
aggregated into the existing daily `audit_log` by user, node, rule and date;
`count` is added rather than treated as a separate row. The `action` column
keeps the highest reported rank (`ban` > `block` > `log`) when rows are merged.
Target/network/IP are not persisted because the shared soga audit schema has no
detail columns. Soga nodes continue to receive only `block` rules and their
audit reports remain compatible; the admin audit-log API now returns `action`.

## Protocol coverage

| Protocol | Status |
|---|---|
| VMess, VLESS, Trojan | TCP/WS/gRPC; VLESS also XHTTP |
| Hysteria 2 | supported |
| AnyTLS | supported |
| Mieru | supported for v2node builds that support Mieru |
| Shadowsocks legacy | supported |
| Shadowsocks 2022 | supported through `ss2022_mode=v2node` |
| SOCKS5 | rejected (not a v2node protocol) |
| TUIC | supported (v2node core 1.0.94+ and soga node) |
| Hysteria 1 | soga node uses `version=1`; not exposed to v2node |
| NaiveProxy, ShadowsocksR, WireGuard | subscription protocols; not exposed to v2node because the bundled core has no inbound for them (soga node support depends on the node build) |
| AmneziaWG | not implemented by this GoBoard version |

The following are intentionally rejected when enabling v2node: h2/HTTP
transports (the soga transport set is wider than v2node's), Shadowsocks TLS
obfs, and VLESS encryption with more than one key. Shadowsocks 2022 is
supported through `ss2022_mode=v2node`, which uses the public v2node build's
`base64(uuid)` user-key derivation; `standard` remains the soga-compatible
mode and is rejected for v2node. TUIC nodes use the core's TUIC inbound and
the same node token/user API.

TLS settings include the certificate mode/file fields, REALITY
`dest`/`server_port` split, ECH key, short ids and VLESS ML-KEM settings. The
soga transport features that v2node does not implement are not emitted.
