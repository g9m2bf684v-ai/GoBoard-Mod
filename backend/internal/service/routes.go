package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"net"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/pelletier/go-toml/v2"

	"goboard/internal/billing"
	"goboard/internal/httpx"
	"goboard/internal/node"
	"goboard/internal/store"
	"goboard/internal/store/db"
)

// Routes 管理路由规则与代理出口，并生成节点使用的规则和配置文件。
type Routes struct {
	store *store.Store
}

func NewRoutes(s *store.Store) *Routes { return &Routes{store: s} }

type RouteAction string

const (
	// RouteBlock 禁止访问并记录审计日志
	RouteBlock RouteAction = "block"
	// RouteLog 只记录审计日志，不拦截连接
	RouteLog RouteAction = "log"
	// RouteBan 拦截访问并封禁触发规则的用户
	RouteBan RouteAction = "ban"
	// RouteDirect 不经过审计和代理出口，直接连接
	RouteDirect RouteAction = "direct"
	// RouteDNS 用指定的 DNS 解析
	RouteDNS RouteAction = "dns"
	// RouteProxy 经代理出口连接
	RouteProxy RouteAction = "proxy"
)

// matchAll 匹配全部目标地址，只用于 direct 和 proxy。
const matchAll = "*"

type RouteRuleInput struct {
	Name   string      `json:"name"`
	Action RouteAction `json:"action"`
	// Matches 是 soga 格式的匹配规则，满足任意一条即可
	Matches []string `json:"matches"`
	// AllServers 为 false 时只作用于 ServerIDs，指定的节点全部删除后不作用于任何节点
	AllServers bool    `json:"all_servers"`
	ServerIDs  []int64 `json:"server_ids"`
	// DNS 是逗号分隔的 DNS 地址，只用于 dns
	DNS string `json:"dns"`
	// OutboundID 是代理出口，只用于 proxy
	OutboundID *int64 `json:"outbound_id"`
}

const (
	maxRouteMatches = 1000
	maxDNSLength    = 512
)

func (in *RouteRuleInput) normalize() (err error) {
	if in.Name, err = normalizeName(in.Name); err != nil {
		return err
	}
	dns, outboundID := in.DNS, in.OutboundID
	in.DNS, in.OutboundID = "", nil
	switch in.Action {
	case RouteLog, RouteBlock, RouteBan, RouteDirect:
	case RouteDNS:
		if in.DNS, err = normalizeDNS(dns); err != nil {
			return err
		}
	case RouteProxy:
		if in.OutboundID = outboundID; outboundID == nil {
			return httpx.Invalid("请选择出站")
		}
	default:
		return httpx.Invalid("动作不正确")
	}
	if err := in.normalizeMatches(); err != nil {
		return err
	}
	if in.AllServers {
		in.ServerIDs = nil
		return nil
	}
	in.ServerIDs = slices.Compact(slices.Sorted(slices.Values(in.ServerIDs)))
	if len(in.ServerIDs) == 0 {
		return httpx.Invalid("请选择节点")
	}
	if len(in.ServerIDs) > maxServerBatch {
		return httpx.Invalidf("每次最多操作 %d 个节点", maxServerBatch)
	}
	return nil
}

func (in *RouteRuleInput) normalizeMatches() error {
	if len(in.Matches) == 0 {
		return httpx.Invalid("请填写匹配规则")
	}
	if len(in.Matches) > maxRouteMatches {
		return httpx.Invalidf("匹配规则最多 %d 条", maxRouteMatches)
	}
	for i, match := range in.Matches {
		match, err := node.NormalizeRule(match)
		if err != nil {
			return err
		}
		in.Matches[i] = match
		switch in.Action {
		case RouteDirect, RouteProxy:
		case RouteDNS:
			if match == matchAll || !node.MatchesDomain(match) {
				return httpx.Invalidf("DNS 规则只能匹配域名：%s", match)
			}
		case RouteLog, RouteBlock, RouteBan:
			if match == matchAll {
				return httpx.Invalid("审计规则不能匹配全部地址")
			}
		}
	}
	return nil
}

// normalizeDNS 校验逗号分隔的 DNS 地址：主机、主机:端口，或 tcp://、tcp-tls://、https:// 网址。
func normalizeDNS(s string) (string, error) {
	var out []string
	for address := range strings.SplitSeq(s, ",") {
		if address = strings.TrimSpace(address); address == "" {
			continue
		}
		if !validDNS(address) {
			return "", httpx.Invalidf("DNS 地址不正确：%s", address)
		}
		out = append(out, address)
	}
	joined := strings.Join(out, ",")
	if joined == "" || len(joined) > maxDNSLength {
		return "", httpx.Invalidf("请填写 DNS 地址，总长度不能超过 %d 个字符", maxDNSLength)
	}
	return joined, nil
}

func validDNS(address string) bool {
	scheme, host, ok := strings.Cut(address, "://")
	if !ok {
		host = address
	} else if scheme == "https" {
		u, err := url.Parse(address)
		return err == nil && u.User == nil && u.RawQuery == "" && u.Fragment == "" && validHostPort(u.Host) &&
			outboundPathPattern.MatchString(u.EscapedPath()) && u.String() == address
	} else if scheme != "tcp" && scheme != "tcp-tls" {
		return false
	}
	return validHostPort(host)
}

// validHostPort 接受主机或主机:端口，带端口的 IPv6 需要方括号。
func validHostPort(s string) bool {
	if node.ValidHost(s) {
		return true
	}
	host, port, err := net.SplitHostPort(s)
	if err != nil {
		host = strings.TrimSuffix(strings.TrimPrefix(s, "["), "]")
		_, err := netip.ParseAddr(host)
		return err == nil && s == "["+host+"]"
	}
	n, err := strconv.ParseUint(port, 10, 16)
	return err == nil && n > 0 && node.ValidHost(host)
}

func (r *Routes) CreateRule(ctx context.Context, in RouteRuleInput) (id int64, err error) {
	if err := in.normalize(); err != nil {
		return 0, err
	}
	err = r.store.Tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		if err := in.lockServers(ctx, q); err != nil {
			return err
		}
		if _, err := q.LockRouteRules(ctx); err != nil {
			return err
		}
		id, err = q.CreateRouteRule(ctx, db.CreateRouteRuleParams{
			Name: in.Name, Action: string(in.Action), Matches: billing.Tags(in.Matches), AllServers: in.AllServers,
			Dns: in.DNS, OutboundID: in.OutboundID,
		})
		if err != nil {
			return err
		}
		return in.addServers(ctx, q, id)
	})
	return id, translate(err)
}

func (r *Routes) UpdateRule(ctx context.Context, id int64, in RouteRuleInput) error {
	if err := in.normalize(); err != nil {
		return err
	}
	return translate(r.store.Tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		if err := in.lockServers(ctx, q); err != nil {
			return err
		}
		if _, err := q.LockRouteRule(ctx, id); err != nil {
			return notFound(err)
		}
		err := q.UpdateRouteRule(ctx, db.UpdateRouteRuleParams{
			Name: in.Name, Action: string(in.Action), Matches: billing.Tags(in.Matches), AllServers: in.AllServers,
			Dns: in.DNS, OutboundID: in.OutboundID, ID: id,
		})
		if err != nil {
			return err
		}
		if err := q.ClearRouteRuleServers(ctx, id); err != nil {
			return err
		}
		return in.addServers(ctx, q, id)
	}))
}

// lockServers 锁定指定的节点。先锁节点再锁规则，与删除节点、写入审计日志的顺序一致。
func (in *RouteRuleInput) lockServers(ctx context.Context, q *db.Queries) error {
	if len(in.ServerIDs) == 0 {
		return nil
	}
	ids, err := q.ShareParentServers(ctx, in.ServerIDs)
	if err == nil && len(ids) != len(in.ServerIDs) {
		err = errServersChanged
	}
	return err
}

func (in *RouteRuleInput) addServers(ctx context.Context, q *db.Queries, id int64) error {
	for _, serverID := range in.ServerIDs {
		if err := q.AddRouteRuleServer(ctx, db.AddRouteRuleServerParams{RuleID: id, ServerID: serverID}); err != nil {
			return err
		}
	}
	return nil
}

func (r *Routes) DeleteRule(ctx context.Context, id int64) error {
	return affected(r.store.DeleteRouteRule(ctx, id))
}

// SortRules 按 ids 的顺序排列规则，ids 必须包含全部规则。
func (r *Routes) SortRules(ctx context.Context, ids []int64) error {
	return r.store.Tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		existing, err := q.LockRouteRules(ctx)
		if err != nil {
			return err
		}
		if !slices.Equal(slices.Sorted(slices.Values(ids)), existing) {
			return httpx.Conflict("规则列表已变化，请刷新后重试")
		}
		for i, id := range ids {
			if err := q.UpdateRouteRuleSort(ctx, db.UpdateRouteRuleSortParams{Sort: int32(i + 1), ID: id}); err != nil {
				return err
			}
		}
		return nil
	})
}

// RouteRule 是一条路由规则，ServerIDs 只在 AllServers 为 false 时有内容。
type RouteRule struct {
	ID int64 `json:"id"`
	RouteRuleInput
}

func (r *RouteRule) appliesTo(s *db.Server) bool {
	return r.AllServers || slices.Contains(r.ServerIDs, s.ID)
}

// Rules 按顺序返回全部规则。
func (r *Routes) Rules(ctx context.Context) ([]RouteRule, error) {
	rows, err := r.store.ListRouteRules(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]RouteRule, len(rows))
	for i, row := range rows {
		rule := row.AuditRule
		out[i] = RouteRule{ID: rule.ID, RouteRuleInput: RouteRuleInput{
			Name: rule.Name, Action: RouteAction(rule.Action), Matches: rule.Matches, AllServers: rule.AllServers,
			DNS: rule.Dns, OutboundID: rule.OutboundID,
		}}
		if err := json.Unmarshal(row.ServerIds, &out[i].ServerIDs); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// matches 返回作用于该节点的指定动作的规则，每个匹配条件一项。
func (r *Routes) matches(ctx context.Context, server *db.Server, action RouteAction) ([]nodeRule, error) {
	return r.matchesActions(ctx, server, action)
}

// matchesActions returns the matching conditions of every applicable rule whose
// action is one of actions. Audit rules need all three actions, while soga
// routes keep requesting a single action.
func (r *Routes) matchesActions(ctx context.Context, server *db.Server, actions ...RouteAction) ([]nodeRule, error) {
	rules, err := r.Rules(ctx)
	if err != nil {
		return nil, err
	}
	out := []nodeRule{}
	for _, rule := range rules {
		if !rule.appliesTo(server) || !slices.Contains(actions, rule.Action) {
			continue
		}
		for _, match := range rule.Matches {
			out = append(out, nodeRule{ID: rule.ID, Rule: match, Action: rule.Action})
		}
	}
	return out, nil
}

// sogaConfig 是节点的 soga 使用的路由与 DNS 配置。
type sogaConfig struct {
	routes []sogaRoute
	dns    []dnsServer
}

type sogaRoute struct {
	Rules []string  `toml:"rules"`
	Outs  []sogaOut `toml:"outs"`
}

// sogaOut 的 OutboundSettings 在直连时为 nil。
type sogaOut struct {
	Type string `toml:"type"`
	*OutboundSettings
}

type dnsServer struct {
	addresses string
	rules     []string
}

// config 生成节点的配置，server 不能是子节点。
func (r *Routes) config(ctx context.Context, server *db.Server) (*sogaConfig, error) {
	rules, outbounds, err := r.rulesWithOutbounds(ctx)
	if err != nil {
		return nil, err
	}
	return newSogaConfig(server, rules, outbounds), nil
}

// rulesWithOutbounds 返回全部规则，以及按 ID 查找的出站。
func (r *Routes) rulesWithOutbounds(ctx context.Context) ([]RouteRule, map[int64]*Outbound, error) {
	rules, err := r.Rules(ctx)
	if err != nil {
		return nil, nil, err
	}
	outbounds, err := r.Outbounds(ctx)
	if err != nil {
		return nil, nil, err
	}
	byID := make(map[int64]*Outbound, len(outbounds))
	for i := range outbounds {
		byID[outbounds[i].ID] = &outbounds[i]
	}
	return rules, byID, nil
}

// nodeRoute 是节点按顺序匹配的一条规则，Outbound 只用于代理。
type nodeRoute struct {
	Name     string        `json:"name"`
	Action   RouteAction   `json:"action"`
	Rules    []string      `json:"rules"`
	Outbound *nodeOutbound `json:"outbound,omitempty"`
}

type nodeOutbound struct {
	Type OutboundType `json:"type"`
	OutboundSettings
}

// nodeRoutes 返回作用于该节点的规则，不包括从 audit_rules 接口下发的审计规则。
func (r *Routes) nodeRoutes(ctx context.Context, server *db.Server) ([]nodeRoute, error) {
	rules, outbounds, err := r.rulesWithOutbounds(ctx)
	if err != nil {
		return nil, err
	}
	out := []nodeRoute{}
	for _, rule := range rules {
		if !rule.appliesTo(server) {
			continue
		}
		route := nodeRoute{Name: rule.Name, Action: rule.Action, Rules: rule.Matches}
		switch rule.Action {
		case RouteLog, RouteBlock, RouteBan:
			continue
		case RouteDirect, RouteDNS:
		case RouteProxy:
			// 出站在规则之后读取，其间规则和出站可能都已被删除
			o := outbounds[*rule.OutboundID]
			if o == nil {
				continue
			}
			route.Outbound = &nodeOutbound{o.Type, o.Settings}
		}
		out = append(out, route)
	}
	return out, nil
}

func newSogaConfig(server *db.Server, rules []RouteRule, outbounds map[int64]*Outbound) *sogaConfig {
	c := &sogaConfig{}
	for _, rule := range rules {
		if !rule.appliesTo(server) {
			continue
		}
		switch rule.Action {
		case RouteLog, RouteBlock, RouteBan:
		case RouteDNS:
			c.addDNS(&rule)
		case RouteDirect:
			c.route(rule.Matches, sogaOut{Type: "direct"})
		case RouteProxy:
			// 出站在规则之后读取，其间规则和出站可能都已被删除
			if out := outbounds[*rule.OutboundID]; out != nil {
				c.route(rule.Matches, sogaOut{string(out.Type), &out.Settings})
			}
		}
	}
	// 没有匹配任何路由的连接会被 soga 关闭
	c.route([]string{matchAll}, sogaOut{Type: "direct"})
	return c
}

func (c *sogaConfig) route(rules []string, out sogaOut) {
	c.routes = append(c.routes, sogaRoute{Rules: rules, Outs: []sogaOut{out}})
}

// addDNS 合并 DNS 地址相同的规则。
func (c *sogaConfig) addDNS(rule *RouteRule) {
	for i := range c.dns {
		if c.dns[i].addresses == rule.DNS {
			c.dns[i].rules = append(c.dns[i].rules, rule.Matches...)
			return
		}
	}
	c.dns = append(c.dns, dnsServer{rule.DNS, slices.Clone(rule.Matches)})
}

func (c *sogaConfig) routesTOML() ([]byte, error) {
	return toml.Marshal(struct {
		Enable bool        `toml:"enable"`
		Routes []sogaRoute `toml:"routes"`
	}{true, c.routes})
}

// dnsYAML 每行一个 DNS，键和值都写成 JSON：它是 YAML 的子集，不同解析器得到的内容一致。
func (c *sogaConfig) dnsYAML() ([]byte, error) {
	if len(c.dns) == 0 {
		return []byte("{}\n"), nil
	}
	var out []byte
	for _, server := range c.dns {
		key, err := json.Marshal(server.addresses)
		if err != nil {
			return nil, err
		}
		value, err := json.Marshal(map[string]any{"strategy": "ipv4_first", "rules": server.rules})
		if err != nil {
			return nil, err
		}
		out = append(append(append(append(out, key...), ": "...), value...), '\n')
	}
	return out, nil
}

// AuditRuleInput is the dedicated audit-rule form. Only audit actions (log,
// block, ban) are allowed here; direct/dns/proxy stay in the route-rule API so
// a UI mistake cannot turn an audit rule into a routing rule.
type AuditRuleInput struct {
	Name       string      `json:"name"`
	Action     RouteAction `json:"action"`
	Matches    []string    `json:"matches"`
	AllServers bool        `json:"all_servers"`
	ServerIDs  []int64     `json:"server_ids"`
}

func (in AuditRuleInput) routeInput() RouteRuleInput {
	action := in.Action
	if action == "" {
		action = RouteBlock
	}
	return RouteRuleInput{
		Name: in.Name, Action: action, Matches: in.Matches,
		AllServers: in.AllServers, ServerIDs: in.ServerIDs,
	}
}

// isAuditAction reports whether an action is an audit rule action. Routing
// actions (direct, dns, proxy) are not audit rules.
func isAuditAction(action RouteAction) bool {
	return action == RouteLog || action == RouteBlock || action == RouteBan
}

func auditActionRank(action RouteAction) int {
	switch action {
	case RouteBan:
		return 3
	case RouteBlock:
		return 2
	case RouteLog:
		return 1
	default:
		return 0
	}
}

// AuditRules returns only the block rules that are pushed to soga's /audit_rules.
func (r *Routes) AuditRules(ctx context.Context) ([]RouteRule, error) {
	all, err := r.Rules(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]RouteRule, 0, len(all))
	for _, rule := range all {
		if rule.Action == RouteBlock {
			out = append(out, rule)
		}
	}
	return out, nil
}

// AuditRulesAll 返回全部审计动作（log、block、ban）供管理端展示。
// soga 节点使用的 AuditRules 仍然只返回 block。
func (r *Routes) AuditRulesAll(ctx context.Context) ([]RouteRule, error) {
	all, err := r.Rules(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]RouteRule, 0, len(all))
	for _, rule := range all {
		if isAuditAction(rule.Action) {
			out = append(out, rule)
		}
	}
	return out, nil
}

func (r *Routes) CreateAuditRule(ctx context.Context, in AuditRuleInput) (int64, error) {
	if in.Action != "" && !isAuditAction(in.Action) {
		return 0, httpx.Invalid("审计动作只能是 log、block 或 ban")
	}
	return r.CreateRule(ctx, in.routeInput())
}

func (r *Routes) UpdateAuditRule(ctx context.Context, id int64, in AuditRuleInput) error {
	if in.Action != "" && !isAuditAction(in.Action) {
		return httpx.Invalid("审计动作只能是 log、block 或 ban")
	}
	return r.UpdateRule(ctx, id, in.routeInput())
}

// DeleteAuditRule deletes an audit rule; deleting a routing rule through this
// endpoint is rejected so the audit UI cannot remove routing rules by ID.
func (r *Routes) DeleteAuditRule(ctx context.Context, id int64) error {
	rule, err := r.ruleByID(ctx, id)
	if err != nil {
		return err
	}
	if !isAuditAction(rule.Action) {
		return httpx.ErrNotFound
	}
	return r.DeleteRule(ctx, id)
}

func (r *Routes) ruleByID(ctx context.Context, id int64) (*RouteRule, error) {
	rules, err := r.Rules(ctx)
	if err != nil {
		return nil, err
	}
	for i := range rules {
		if rules[i].ID == id {
			return &rules[i], nil
		}
	}
	return nil, httpx.ErrNotFound
}

// v2nodeRoute is the route shape consumed by the v2node core. The id is
// informational; match/action/action_value are the executable parts.
type v2nodeRoute struct {
	ID          int64    `json:"id"`
	Match       []string `json:"match"`
	Action      string   `json:"action"`
	ActionValue *string  `json:"action_value,omitempty"`
}

// splitV2NodeMatches converts soga's match strings into the fields used by
// xray's router. Domain rules already use the same prefixes as xray
// (domain/full/regexp/geosite); IP and port rules move to their own action.
func splitV2NodeMatches(matches []string) (domains, ips, ports []string) {
	for _, match := range matches {
		kind, value, ok := strings.Cut(match, ":")
		if !ok {
			// soga treats a bare rule as a domain match; xray needs the prefix.
			domains = append(domains, "domain:"+match)
			continue
		}
		switch kind {
		case "ip":
			ips = append(ips, value)
		case "geoip":
			ips = append(ips, match)
		case "port":
			ports = append(ports, value)
		case "domain", "full", "regexp", "geosite":
			domains = append(domains, match)
		default:
			// Unknown kinds are rejected by route normalization; skipping keeps
			// one malformed legacy rule from breaking the whole node config.
		}
	}
	return domains, ips, ports
}

// v2nodeRoutes builds the routes block for /api/v2/server/config from the
// same ordered rules that feed soga. Routes marked direct are unnecessary
// because v2node's default outbound is direct. Block, DNS and supported proxy
// outbounds are emitted.
func (r *Routes) v2nodeRoutes(ctx context.Context, server *db.Server) ([]any, error) {
	rules, outbounds, err := r.rulesWithOutbounds(ctx)
	if err != nil {
		return nil, err
	}
	out := []any{}
	for i := range rules {
		rule := &rules[i]
		if !rule.appliesTo(server) {
			continue
		}
		domains, ips, ports := splitV2NodeMatches(rule.Matches)
		switch rule.Action {
		case RouteBlock:
			if len(domains) > 0 {
				out = append(out, v2nodeRoute{ID: rule.ID, Match: domains, Action: "block"})
			}
			if len(ips) > 0 {
				out = append(out, v2nodeRoute{ID: rule.ID, Match: ips, Action: "block_ip"})
			}
			if len(ports) > 0 {
				out = append(out, v2nodeRoute{ID: rule.ID, Match: ports, Action: "block_port"})
			}
		case RouteDNS:
			if len(domains) == 0 {
				continue
			}
			for _, address := range strings.Split(rule.DNS, ",") {
				address = strings.TrimSpace(address)
				if address == "" {
					continue
				}
				value := address
				out = append(out, v2nodeRoute{ID: rule.ID, Match: domains, Action: "dns", ActionValue: &value})
			}
		case RouteProxy:
			if rule.OutboundID == nil {
				continue
			}
			outbound := outbounds[*rule.OutboundID]
			if outbound == nil {
				continue
			}
			value, ok := v2nodeOutboundJSON(outbound)
			if !ok {
				continue
			}
			if len(domains) > 0 {
				out = append(out, v2nodeRoute{ID: rule.ID, Match: domains, Action: "route", ActionValue: &value})
			}
			if len(ips) > 0 {
				out = append(out, v2nodeRoute{ID: rule.ID, Match: ips, Action: "route_ip", ActionValue: &value})
			}
		case RouteDirect:
			// Direct is the default outbound in v2node.
		case RouteLog, RouteBan:
			// Audit actions are delivered through the audit-rules endpoint.
		}
	}
	return out, nil
}

// v2nodeOutboundJSON converts a GoBoard Outbound into the xray outbound JSON
// expected by v2node's "route" action. Types the v2node core cannot execute
// are skipped rather than emitted as an invalid config.
func v2nodeOutboundJSON(outbound *Outbound) (string, bool) {
	if outbound == nil {
		return "", false
	}
	s := outbound.Settings
	tag := "outbound-" + strconv.FormatInt(outbound.ID, 10)
	payload := map[string]any{
		"tag": tag,
	}
	switch outbound.Type {
	case OutboundSocks, OutboundHTTP:
		protocol := "socks"
		if outbound.Type == OutboundHTTP {
			protocol = "http"
		}
		users := []any{}
		if s.Username != "" || s.Password != "" {
			users = append(users, map[string]any{"user": s.Username, "pass": string(s.Password)})
		}
		server := map[string]any{"address": s.Server, "port": s.Port}
		if len(users) > 0 {
			server["users"] = users
		}
		payload["protocol"] = protocol
		payload["settings"] = map[string]any{"servers": []any{server}}
	case OutboundShadowsocks:
		payload["protocol"] = "shadowsocks"
		payload["settings"] = map[string]any{"servers": []any{map[string]any{
			"address": s.Server, "port": s.Port, "method": s.Cipher, "password": string(s.Password),
		}}}
	case OutboundTrojan:
		payload["protocol"] = "trojan"
		payload["settings"] = map[string]any{"servers": []any{map[string]any{
			"address": s.Server, "port": s.Port, "password": string(s.Password),
		}}}
	case OutboundVMess:
		payload["protocol"] = "vmess"
		payload["settings"] = map[string]any{"vnext": []any{map[string]any{
			"address": s.Server, "port": s.Port,
			"users": []any{map[string]any{"id": string(s.UUID), "alterId": 0, "security": "auto"}},
		}}}
	case OutboundVLess:
		payload["protocol"] = "vless"
		payload["settings"] = map[string]any{"vnext": []any{map[string]any{
			"address": s.Server, "port": s.Port,
			"users": []any{map[string]any{"id": string(s.UUID), "encryption": "none", "flow": s.Flow}},
		}}}
	case OutboundAnyTLS:
		payload["protocol"] = "anytls"
		payload["settings"] = map[string]any{"servers": []any{map[string]any{
			"address": s.Server, "port": s.Port, "password": string(s.Password),
		}}}
	case OutboundHysteria2:
		// The v2node build uses xray's hysteria outbound, whose JSON settings
		// differ from soga's. Leave it out instead of risking an invalid core.
		return "", false
	default:
		return "", false
	}
	if stream := v2nodeStreamSettings(outbound.Type, s); stream != nil {
		payload["streamSettings"] = stream
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return "", false
	}
	return string(encoded), true
}

func v2nodeStreamSettings(kind OutboundType, s OutboundSettings) map[string]any {
	if kind == OutboundShadowsocks || kind == OutboundSocks || kind == OutboundHTTP {
		return nil
	}
	network := s.Network
	if network == "" {
		network = "tcp"
	}
	stream := map[string]any{"network": network}
	if kind == OutboundTrojan || kind == OutboundAnyTLS || s.TLS || s.RealityPublicKey != "" {
		if s.RealityPublicKey != "" {
			sni := s.SNI
			if sni == "" {
				sni = s.Server
			}
			stream["security"] = "reality"
			stream["realitySettings"] = map[string]any{
				"serverName": sni, "publicKey": s.RealityPublicKey, "shortId": s.RealityShortID,
				"fingerprint": "chrome", "spiderX": "/",
			}
		} else {
			sni := s.SNI
			if sni == "" {
				sni = s.Server
			}
			stream["security"] = "tls"
			stream["tlsSettings"] = map[string]any{"serverName": sni, "allowInsecure": s.SkipCertVerify}
		}
	}
	switch network {
	case "ws":
		stream["wsSettings"] = map[string]any{"path": s.WSPath}
	case "grpc":
		stream["grpcSettings"] = map[string]any{"serviceName": s.ServiceName}
	}
	return stream
}
