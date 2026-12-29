// Package guard implements subscription-side protection: external Clash merge and
// node-level UA whitelist filtering. It has no Redis dependency; fetched node data is
// kept in a bounded in-memory cache and filtered per request.
package guard

import (
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"goboard/internal/httpx"
	"goboard/internal/node"
)

// Settings is the admin-editable guard configuration (setting group "guard").
type Settings struct {
	ExternalClashEnabled bool                `json:"external_clash_enabled"`
	ExternalClashRules   []ExternalClashRule `json:"external_clash_rules"`
	NodeWhitelistRules   []NodeWhitelistRule `json:"node_whitelist_rules"`
	DomainRewriteRules   []DomainRewriteRule `json:"domain_rewrite_rules"`
}

// ExternalClashRule merges one remote Clash subscription into matching user
// subscriptions. TargetType is all, plan, user or group.
type ExternalClashRule struct {
	ID             int64    `json:"id"`
	Enabled        bool     `json:"enabled"`
	Name           string   `json:"name"`
	URL            string   `json:"url"`
	Prefix         string   `json:"prefix"`
	FilterRegex    string   `json:"filter_regex"`
	CacheMinutes   int32    `json:"cache_minutes"`
	TargetType     string   `json:"target_type"`
	TargetPlans    []int64  `json:"target_plans"`
	TargetUsers    []string `json:"target_users"`
	TargetGroups   []int64  `json:"target_groups"`
	FetchUA        string   `json:"fetch_ua"`
	UAWhitelist    []string `json:"ua_whitelist"`
	UARuleIDs      []int64  `json:"ua_rule_ids"`
	ProxyDNSServer string   `json:"proxy_dns_server"`
}

// NodeWhitelistRule restricts matching nodes to clients whose UA contains UA.
// AllNodes makes the rule apply to every node after external merge (internal and
// external Clash nodes). A node not referenced by any rule stays unrestricted unless
// at least one AllNodes rule exists, in which case all nodes are gated.
type NodeWhitelistRule struct {
	ID       int64     `json:"id"`
	Name     string    `json:"name"`
	UA       string    `json:"ua"`
	AllNodes bool      `json:"all_nodes"`
	Nodes    []NodeRef `json:"nodes"`
	Remark   string    `json:"remark"`
}

// DomainRewriteRule rewrites the server address when the request UA matches.
type DomainRewriteRule struct {
	UA     string `json:"ua"`
	Domain string `json:"domain"`
	IP     string `json:"ip"`
}

// NodeRef identifies an internal server (protocol + server ID) or an external node
// ("external" + positive synthetic ID).
type NodeRef struct {
	Type string `json:"type"`
	ID   int64  `json:"id"`
}

// DefaultSettings returns the empty guard configuration with panel-only device limits
// remaining a separate ServerSettings option.
func DefaultSettings() Settings {
	return Settings{
		ExternalClashRules: []ExternalClashRule{}, NodeWhitelistRules: []NodeWhitelistRule{},
		DomainRewriteRules: []DomainRewriteRule{},
	}
}

var allowedNodeTypes = map[string]bool{
	string(node.VMess): true, string(node.VLess): true, string(node.Trojan): true,
	string(node.Shadowsocks): true, string(node.Hysteria): true, string(node.Hysteria1): true,
	string(node.TUIC): true, string(node.Naive): true, string(node.SSR): true, string(node.WireGuard): true,
	string(node.AnyTLS): true, string(node.Mieru): true, string(node.Socks): true, "external": true,
}

// Normalize validates and canonicalizes the guard settings.
func (s *Settings) Normalize() error {
	if len(s.ExternalClashRules) > 100 {
		return httpx.Invalid("外部 Clash 规则最多 100 条")
	}
	seenIDs := map[int64]bool{}
	maxID := int64(0)
	for i := range s.ExternalClashRules {
		r := &s.ExternalClashRules[i]
		r.URL = strings.TrimSpace(r.URL)
		r.Name = strings.TrimSpace(r.Name)
		r.Prefix = strings.TrimSpace(r.Prefix)
		r.FilterRegex = strings.TrimSpace(r.FilterRegex)
		r.TargetType = strings.ToLower(strings.TrimSpace(r.TargetType))
		if r.TargetType == "" {
			r.TargetType = "all"
		}
		switch r.TargetType {
		case "all", "plan", "user", "group":
		default:
			return httpx.Invalid("外部 Clash 规则生效范围不正确")
		}
		if len(r.Name) > 80 || len(r.Prefix) > 80 || len(r.FetchUA) > 255 || len(r.FilterRegex) > 512 {
			return httpx.Invalid("外部 Clash 规则字段过长")
		}
		if r.URL != "" {
			u, err := url.Parse(r.URL)
			if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil {
				return httpx.Invalid("外部 Clash 地址应为不含用户信息的 http 或 https 网址")
			}
		}
		if r.Enabled && r.URL == "" {
			return httpx.Invalid("启用的外部 Clash 规则必须填写地址")
		}
		doh, err := normalizeDoHURL(r.ProxyDNSServer)
		if err != nil {
			return httpx.Invalid(err.Error())
		}
		r.ProxyDNSServer = doh
		if r.FilterRegex != "" {
			if _, err := regexp.Compile(r.FilterRegex); err != nil {
				return httpx.Invalid("外部 Clash 过滤正则不正确")
			}
		}
		if r.CacheMinutes < 0 || r.CacheMinutes > 1440 {
			return httpx.Invalid("外部 Clash 缓存分钟数应在 0 到 1440 之间")
		}
		r.TargetPlans = uniquePositive(r.TargetPlans)
		r.TargetGroups = uniquePositive(r.TargetGroups)
		r.TargetUsers = uniqueStrings(r.TargetUsers, 200)
		r.UAWhitelist = uniqueStrings(r.UAWhitelist, 100)
		r.UARuleIDs = uniquePositive(r.UARuleIDs)
		if len(r.TargetUsers) > 200 || len(r.UAWhitelist) > 100 {
			return httpx.Invalid("外部 Clash 规则列表过长")
		}
		if r.ID <= 0 || seenIDs[r.ID] {
			r.ID = maxID + 1
		}
		seenIDs[r.ID] = true
		if r.ID > maxID {
			maxID = r.ID
		}
	}
	if len(s.DomainRewriteRules) > 200 {
		return httpx.Invalid("域名重写规则最多 200 条")
	}
	for i := range s.DomainRewriteRules {
		r := &s.DomainRewriteRules[i]
		r.UA = strings.TrimSpace(r.UA)
		r.Domain = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(r.Domain)), ".")
		r.IP = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(r.IP)), ".")
		if r.UA == "" || len(r.UA) > 255 {
			return httpx.Invalid("域名重写规则的 UA 关键词不能为空且不能超过 255 个字符")
		}
		if r.Domain == "" || !node.ValidHost(r.Domain) {
			return httpx.Invalid("域名重写规则的原域名不正确")
		}
		if r.IP == "" || !node.ValidHost(r.IP) {
			return httpx.Invalid("域名重写规则的目标地址不正确")
		}
	}
	// Node whitelist IDs are stable references from external rules. Assign missing IDs
	// after external rules so newly-created entries do not collide with existing ones.
	if len(s.NodeWhitelistRules) > 200 {
		return httpx.Invalid("节点 UA 白名单规则最多 200 条")
	}
	seenIDs = map[int64]bool{}
	maxID = 0
	for i := range s.NodeWhitelistRules {
		r := &s.NodeWhitelistRules[i]
		r.Name = strings.TrimSpace(r.Name)
		r.UA = strings.TrimSpace(r.UA)
		r.Remark = strings.TrimSpace(r.Remark)
		if r.UA == "" {
			return httpx.Invalid("节点 UA 白名单规则必须填写 UA 关键词")
		}
		if len(r.UA) > 255 || len(r.Name) > 80 || len(r.Remark) > 255 {
			return httpx.Invalid("节点 UA 白名单规则字段过长")
		}
		if len(r.Nodes) > 1000 {
			return httpx.Invalid("单条 UA 规则最多列出 1000 个节点")
		}
		seen := map[string]bool{}
		nodes := make([]NodeRef, 0, len(r.Nodes))
		for _, n := range r.Nodes {
			n.Type = strings.ToLower(strings.TrimSpace(n.Type))
			if n.ID <= 0 || !allowedNodeTypes[n.Type] {
				return httpx.Invalid("节点 UA 白名单规则中的节点不正确")
			}
			key := n.Type + ":" + strconv.FormatInt(n.ID, 10)
			if seen[key] {
				continue
			}
			seen[key] = true
			nodes = append(nodes, n)
		}
		r.Nodes = nodes
		if r.ID <= 0 || seenIDs[r.ID] {
			r.ID = maxID + 1
		}
		seenIDs[r.ID] = true
		if r.ID > maxID {
			maxID = r.ID
		}
	}
	return nil
}

func uniquePositive(in []int64) []int64 {
	seen := map[int64]bool{}
	out := make([]int64, 0, len(in))
	for _, v := range in {
		if v > 0 && !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}

func uniqueStrings(in []string, max int) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, v := range in {
		v = strings.TrimSpace(v)
		if v == "" || seen[strings.ToLower(v)] {
			continue
		}
		seen[strings.ToLower(v)] = true
		out = append(out, v)
		if max > 0 && len(out) >= max {
			break
		}
	}
	return out
}
