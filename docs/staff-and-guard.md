# Staff access and subscription guard (2C)

## Staff role

`user.is_staff` is the staff flag added by migration `00066_staff.sql`. Staff consoles
are served only under the configured `staff_path` (`/{staff_path}/...`); `/`, `/login`,
`/dashboard` and any other path without that prefix return `404`. When no dealer
sub-site exists, the built-in `/staff/` path remains as the default fallback. The staff
token cannot authenticate against `/api/v1/admin`, and admin/user tokens cannot
authenticate against the staff API. Admin users can enable the staff flag from
**Users → edit → 员工** and configure each dealer's `staff_path` in **Sub-sites**.

The staff client scope is a hard SQL condition:

- `user.inviter_id = current staff id`
- `user.is_admin = FALSE`
- `user.is_staff = FALSE`

The same `inviter_id` condition and admin/staff exclusion are enforced in the device
service (`ListForStaff`, `KickForStaff`). Staff therefore cannot read or kick devices of
administrators or other staff even if one of those accounts was originally invited by
them. Staff cannot change plans, orders, settings, machines, risk rules or any other
administrator resource.

The Staff API is:

```
POST   /api/v1/staff/auth/login
POST   /api/v1/staff/auth/logout
GET    /api/v1/staff/profile
PUT    /api/v1/staff/password
GET    /api/v1/staff/sessions
DELETE /api/v1/staff/sessions/:id
DELETE /api/v1/staff/sessions
GET    /api/v1/staff/dashboard
GET    /api/v1/staff/plans
GET    /api/v1/staff/clients?q=&status=&plan_id=&page=&page_size=
GET    /api/v1/staff/clients/:pubid
POST   /api/v1/staff/clients/:pubid/password
POST   /api/v1/staff/clients/:pubid/reset-subscription
POST   /api/v1/staff/clients/:pubid/ban
PUT    /api/v1/staff/clients/:pubid/notes
GET    /api/v1/staff/clients/:pubid/devices
DELETE /api/v1/staff/clients/:pubid/devices/:device
GET    /api/v1/staff/orders?status=&client=&page=&page_size=
GET    /api/v1/staff/invites
POST   /api/v1/staff/invites/generate
GET    /api/v1/staff/commissions?page=&page_size=
GET    /api/v1/staff/withdrawals?page=&page_size=
POST   /api/v1/staff/withdrawals
GET    /api/v1/staff/tickets?status=&q=&page=&page_size=
GET    /api/v1/staff/tickets/:id
POST   /api/v1/staff/tickets/:id/reply
POST   /api/v1/staff/tickets/:id/close
GET    /api/v1/staff/sub-sites
```

Every staff API request, including `auth/login`, must carry
`X-Staff-Path: {staff_path}` for the active mount. A missing, malformed or mismatched
path (or a dealer host owned by another staff account) returns `404`. The staff SPA
derives this header and its router basename from the asset mount injected by the
backend, so redirects after logout or an expired session stay under
`/{staff_path}/login`.

Every client, order, ticket and device query re-applies the hard `inviter_id` scope and
excludes administrator/staff rows in SQL. A resource outside that scope returns `404`
(not `403` with an existence hint), including client detail, password/UUID reset, ban,
notes and ticket replies. The commission list additionally excludes buyers whose account
is an administrator, another staff member or deleted. Staff responses never include
password hashes, node keys, payment credentials or the Cloudflare API token.

Staff sub-sites serve only the staff SPA on their domain, and only under their
`staff_path`; a dealer host no longer exposes a root `/login`. Invite links are
therefore generated against the main user site (`site_url`) so they do not point at a
staff-only host.

The Staff page is served only on the normal site host (not the admin-only host) and is
separate from the admin path. `apiPaths` reserves `staff`, so the subscription path
cannot claim it. When at least one dealer sub-site is enabled, the built-in `/staff/`
fallback is disabled to prevent bypassing a dealer's configured path.

## External Clash merge

The guard is configured at **Subscription guard** (`/guard` in the admin SPA). Settings
are stored in setting group `guard` and contain:

- `external_clash_enabled`
- `external_clash_rules`
- `node_whitelist_rules`
- `domain_rewrite_rules`

Each external rule has a URL, name, node-name prefix, exclude regex, cache TTL, target
scope (`all`, `plan`, `user`, `group`), optional target IDs/public IDs/emails, fetch
User-Agent, a source UA allowlist, optional references to node whitelist rule IDs and
an optional per-source `proxy_dns_server` DoH endpoint.

The post-processing order matches the reference implementation: domain rewrite, then
external Clash, then `v2_server_external` nodes, then node UA whitelist filtering, and
finally payload encryption. Matching external sources are merged into the user's
subscription after their plan nodes. The source is fetched with a bounded HTTP client
that:

- accepts only `http`/`https` URLs and rejects userinfo in the URL;
- resolves the hostname and refuses private, loopback, link-local, multicast,
  documentation and reserved ranges;
- re-checks the destination on every redirect;
- disables environment proxies;
- reuses the same `publicnet` policy as payments, webhooks, backups, DoH and external node
  health/DDNS requests;
- enforces a 5 MB body limit and a 12 second timeout, and caps merged external nodes at
  500 per subscription (5,000 per source cache). Regular-expression filters use Go's
  RE2 engine, so they are linear-time and cannot trigger catastrophic backtracking.

The full parsed node list is cached in bounded process memory (64 sources). Prefix,
exclude-regex and UA filtering are applied on each request, so two users with different
User-Agents never receive a cross-filtered cache result. A source with a DoH endpoint
resolves its node hostnames in the background and caches the result (ten minute TTL,
short failure TTL); the subscription request never blocks on a DNS lookup. The admin
page has a **refresh cache** action and a **test fetch** action; the test returns names
only. Missing referenced UA rules fail closed: the source is skipped rather than being
returned to every user.

### Supported Clash node types

The converter supports Clash `vmess`, `vless`, `trojan`, `ss`, `ssr`, `hysteria`
(v1), `hysteria2`/`hy2`, `tuic`, `naive`, `anytls`, `socks5`, `mieru` and `wireguard`,
including WS/gRPC/H2/HTTP/XHTTP transports and REALITY public-key/short-id overrides. Per-node credentials are carried on `node.Client` in
memory (`FixedUUID`, `FixedPassword`, `FixedUsername`, `RealityPublicKey`,
`RealityShortID`) so the normal subscription renderers never substitute the panel user's
UUID. External nodes are not persisted; their synthetic IDs are negative and stable for
a given URL + node name.

TUIC, NaiveProxy, Hysteria v1, ShadowsocksR and WireGuard are now converted with
fixed per-node credentials. The target subscription capability table still decides
whether a given format can emit each protocol; unsupported formats skip that node
gracefully rather than emitting a broken entry. The target's native protocols
(including Shadowsocks 2022, VMess, VLESS, Trojan, Hysteria 2, AnyTLS, Mieru and
SOCKS5) remain available.

## Node UA whitelist

The second guard section is the **node UA whitelist**. Rules are applied after internal
and external nodes are merged. Each rule contains a UA keyword, an optional list of
`type:id` references and an `all_nodes` switch. Internal nodes use their protocol type;
database external nodes use `external:<v2_server_external.id>`.

- With `all_nodes` on, every internal and external node is gated by that UA, including
  nodes with no explicit reference. This is the shared rule required for nodes that do
  not exist at configuration time.
- With `all_nodes` off, only the listed nodes are restricted. Unreferenced nodes remain
  available.
- Saving the guard settings removes references whose internal or external node no
  longer exists, so deleted nodes do not leave stale whitelist entries.
- When at least one `all_nodes` rule exists it acts as a global allowlist. A node is
  kept when the request UA matches the global keywords or a keyword of a specific rule
  for that node.
- An external source can additionally set its own `ua_whitelist` or reference node
  whitelist rule IDs. This filters the source as a whole; the source cache still stores
  the full node list.

UA matching uses case-insensitive substring semantics. When the raw User-Agent is empty,
the subscription `?flag=` value is used for guard matching (domain rewrite, external
sources and node whitelist); encryption scope continues to use the raw User-Agent. A
request with no UA/flag only passes sources/nodes that have no UA restriction.

## Subscription payload encryption

Settings group `subscribe` contains `encryption_enabled`, `encryption_key`,
`encryption_iv`, `encryption_plan_ids` and `encryption_user_agents`. The key must be
exactly 16 bytes (AES-128-CBC) or 32 bytes (AES-256-CBC), and the configured IV exactly
16 bytes. The final subscription body is PKCS#7 padded, encrypted and base64 encoded.
The response carries `X-Encrypted: 1`, `X-Content-Sha` and `Vary: User-Agent, X-IV`.

Clients may supply `X-IV` to override the configured IV for that request; an invalid
value makes the encrypted response fail instead of silently using another IV. The plan
and UA scope values are optional: when both are set both must match, when only one is
set only that condition must match, and when both are empty encryption applies to every
subscription. UA matching is case-insensitive.

## Device-limit policy

`ServerSettings.DisableNodeDeviceLimit` (`disable_node_device_limit`) defaults to
`true`. In that mode the panel counts active devices and emits the eight notice nodes,
while both soga and v2node user payloads receive `device_limit = 0`. Turning the switch
off restores the plan limit in node payloads. The panel-side quota remains authoritative.
