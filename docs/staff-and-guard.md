# Staff access and subscription guard (2C)

## Staff role

`user.is_staff` is the staff flag added by migration `00066_staff.sql`. A staff account
signs in at `/staff/` and uses `/api/v1/staff`; the staff token cannot authenticate
against `/api/v1/admin`, and admin/user tokens cannot authenticate against the staff
API. Admin users can enable the staff flag from **Users → edit → 员工**.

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
GET    /api/v1/staff/clients?q=&page=&page_size=
GET    /api/v1/staff/clients/:pubid/devices
DELETE /api/v1/staff/clients/:pubid/devices/:device
```

The Staff page is served only on the normal site host (not the admin-only host) and is
separate from the admin path. `apiPaths` reserves `staff`, so the subscription path
cannot claim it.

## External Clash merge

The guard is configured at **Subscription guard** (`/guard` in the admin SPA). Settings
are stored in setting group `guard` and contain:

- `external_clash_enabled`
- `external_clash_rules`
- `node_whitelist_rules`

Each external rule has a URL, name, node-name prefix, exclude regex, cache TTL, target
scope (`all`, `plan`, `user`, `group`), optional target IDs/public IDs/emails, fetch
User-Agent, a source UA allowlist and optional references to node whitelist rule IDs.

Matching rules are merged into the user's subscription *after* their plan nodes. The
source is fetched with a bounded HTTP client that:

- accepts only `http`/`https` URLs and rejects userinfo in the URL;
- resolves the hostname and refuses private, loopback, link-local, multicast,
  documentation and reserved ranges;
- re-checks the destination on every redirect;
- disables environment proxies;
- enforces a 10 MB body limit and a 12 second timeout.

The full parsed node list is cached in bounded process memory (64 sources). Prefix,
exclude-regex and UA filtering are applied on each request, so two users with different
User-Agents never receive a cross-filtered cache result. The admin page has a
**refresh cache** action and a **test fetch** action; the test returns names only.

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
internal `protocol:id` references, and an `all_nodes` switch.

- With `all_nodes` on, every internal and external node is gated by that UA, including
  nodes with no explicit reference. This is the shared rule required for external nodes
  that do not exist at configuration time.
- With `all_nodes` off, only the listed internal nodes are restricted. Unreferenced
  nodes remain available.
- When at least one `all_nodes` rule exists it acts as a global allowlist. A node is
  kept when the request UA matches the global keywords or a keyword of a specific rule
  for that node.
- An external source can additionally set its own `ua_whitelist` or reference node
  whitelist rule IDs. This filters the source as a whole; the source cache still stores
  the full node list.

UA matching uses case-insensitive substring semantics. A request with no UA only passes
sources/nodes that have no UA restriction.

## Device-limit policy

`ServerSettings.DisableNodeDeviceLimit` (`disable_node_device_limit`) defaults to
`true`. In that mode the panel counts active devices and emits the eight notice nodes,
while both soga and v2node user payloads receive `device_limit = 0`. Turning the switch
off restores the plan limit in node payloads. The panel-side quota remains authoritative.
