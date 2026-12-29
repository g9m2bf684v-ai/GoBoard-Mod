package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"goboard/internal/guard"
	"goboard/internal/httpx"
	"goboard/internal/node"
	"goboard/internal/ratelimit"
	"goboard/internal/store"
	"goboard/internal/store/db"
	"goboard/internal/subscribe"
)

// Subscriptions 决定用户能看到和使用哪些节点，并生成订阅。
type Subscriptions struct {
	store     *store.Store
	settings  *SettingsStore
	templates *SubscribeTemplates
	// 客户端每天只更新几次订阅，限制用于防止反复拉取。同一出口 IP 后可能有很多用户，所以放得较宽
	visitors *ratelimit.Visitors
	users    *ratelimit.Limiter
	guard    *guard.Service
	external *ExternalNodes
}

// SetGuard attaches external Clash merge and node UA whitelist filtering.
func (s *Subscriptions) SetGuard(g *guard.Service) { s.guard = g }

// SetExternal attaches the v2_server_external provider. Loading errors are
// deliberately ignored during rendering so internal nodes are never affected.
func (s *Subscriptions) SetExternal(e *ExternalNodes) { s.external = e }

func NewSubscriptions(s *store.Store, settings *SettingsStore, templates *SubscribeTemplates) *Subscriptions {
	return &Subscriptions{
		store: s, settings: settings, templates: templates,
		visitors: ratelimit.NewVisitors(300, 3000, time.Minute), users: ratelimit.New(60, time.Minute),
	}
}

// Servers 返回用户套餐包含的节点，不考虑套餐是否仍有效。
func (s *Subscriptions) Servers(ctx context.Context, user *db.User) ([]db.Server, error) {
	if user.PlanID == nil {
		return nil, nil
	}
	servers, err := s.store.ServersForPlan(ctx, *user.PlanID)
	if err != nil {
		return nil, err
	}
	if err := serverList(servers).inherit(ctx, s.store.Queries); err != nil {
		return nil, err
	}
	if err := s.markSS2022Compat(ctx, servers); err != nil {
		return nil, err
	}
	return servers, nil
}

// markSS2022Compat attaches the per-node SS2022 derivation mode. Child nodes
// inherit their parent's node config, so they also use the parent's mode.
func (s *Subscriptions) markSS2022Compat(ctx context.Context, servers []db.Server) error {
	if len(servers) == 0 {
		return nil
	}
	ids := make([]int64, 0, len(servers))
	seen := map[int64]bool{}
	for _, server := range servers {
		id := server.ID
		if server.ParentID != nil {
			id = *server.ParentID
		}
		if !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	rows, err := s.store.DB.QueryContext(ctx,
		`SELECT server_id, ss2022_mode FROM v2node_node WHERE server_id IN (`+placeholders(len(ids))+`)`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	compat := map[int64]bool{}
	for rows.Next() {
		var id int64
		var mode string
		if err := rows.Scan(&id, &mode); err != nil {
			return err
		}
		compat[id] = mode == "v2node"
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for i := range servers {
		id := servers[i].ID
		if servers[i].ParentID != nil {
			id = *servers[i].ParentID
		}
		servers[i].SS2022V2Node = compat[id]
	}
	return nil
}

var tokenPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)

// ByToken 按订阅令牌取未被封禁的用户，ip 用于限流。
func (s *Subscriptions) ByToken(ctx context.Context, token, ip string) (*db.User, error) {
	if !tokenPattern.MatchString(token) {
		return nil, httpx.ErrNotFound
	}
	if !s.visitors.Take(ip) {
		return nil, httpx.ErrRateLimited
	}
	user, err := s.store.UserBySubscribeToken(ctx, token)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, httpx.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if !s.users.Take(strconv.FormatInt(user.ID, 10)) {
		return nil, httpx.ErrRateLimited
	}
	return &user, nil
}

// SubscriptionQuery 是订阅地址的参数，均可为空。
type SubscriptionQuery struct {
	// Types 是节点协议，Filter 是节点名称的一部分或标签，都可以用 | 或逗号分隔多个，不区分全角半角
	Types, Filter string
	// UserAgent 是本次订阅客户端的原始 UA，只用于外部 Clash 来源和节点 UA 白名单过滤。
	UserAgent string
	// Flag 是订阅请求的 flag 参数，未提供 UA 时作为 UA 匹配的回退值。
	Flag string
	// DeviceBlocked 为 true 时只下发 8 条设备超限提示节点，不泄露真实节点和凭据。
	DeviceBlocked bool
	// IV 是请求头 X-IV，可覆盖订阅加密的固定 IV。
	IV string
}

// guardUA returns the raw User-Agent, falling back to ?flag= when it is empty.
// This matches the reference post-processing chain; encryption keeps using the
// raw UA.
func (q SubscriptionQuery) guardUA() string {
	if q.UserAgent != "" {
		return q.UserAgent
	}
	return q.Flag
}

// Subscription 是生成好的订阅。
type Subscription struct {
	Body        []byte
	ContentType string
	// Headers 是加密等后处理附加的响应头。
	Headers [][2]string
}

// Render 生成订阅。用户不可用时返回一条说明原因的提示，使客户端显示原因而不是更新失败。
func (s *Subscriptions) Render(ctx context.Context, user *db.User, client subscribe.Client, query SubscriptionQuery) (Subscription, error) {
	settings := s.settings.Get()
	r := &subscribe.Request{
		User: user, Client: client, Template: s.templates.get(client.Format, settings), SiteName: settings.Site.Name,
		URL:          query.apply(settings.SubscribeURL(user.SubscribeToken)),
		ShowProtocol: settings.Subscribe.ShowProtocolInName, ShowTags: settings.Subscribe.ShowTagsInName,
	}
	now := time.Now()
	switch StatusOf(user, now) {
	case StatusActive:
		if query.DeviceBlocked {
			// 和设备管理页一致：设备名额已满时只下发 8 条不可连接的提示节点。凭据
			// 不包含用户真实 UUID，避免第二台设备从占位订阅里提取凭据再连真实节点。
			safeUser := *user
			safeUser.Uuid = "00000000-0000-0000-0000-000000000000"
			r.User = &safeUser
			r.Servers = deviceWarningServers()
		} else {
			servers, err := s.Servers(ctx, user)
			if err != nil {
				return Subscription{}, err
			}
			guardCfg := guard.Settings(settings.Guard)
			guardUA := query.guardUA()
			servers = guard.RewriteDomains(servers, guardCfg.DomainRewriteRules, guardUA)
			if s.guard != nil {
				servers = s.guard.MergeExternalClash(ctx, guardCfg, user, servers, guardUA)
			}
			if s.external != nil {
				if external, err := s.external.ServersForUser(ctx, user); err == nil {
					servers = append(servers, external...)
				} else {
					slog.WarnContext(ctx, "读取外部节点失败，继续下发内部节点", "err", err)
				}
			}
			servers = guard.ApplyNodeWhitelist(servers, guardCfg.NodeWhitelistRules, guardUA)
			total := len(servers)
			r.Servers = query.filter(servers)
			if settings.Subscribe.ShowInfoNodes && total > 0 {
				r.Notes = usageNotes(user, now)
			}
			if hidden := total - len(r.Servers); hidden > 0 {
				r.Notes = append(r.Notes, fmt.Sprintf("已按条件隐藏 %d 个节点", hidden))
			}
		}
	case StatusNone:
		r.Notes = []string{"尚未购买套餐"}
	case StatusExpired:
		r.Notes = []string{"套餐已过期，请续费"}
	case StatusExhausted:
		r.Notes = []string{"流量已用完"}
	case StatusBanned:
		return Subscription{}, httpx.ErrNotFound
	default:
		return Subscription{}, fmt.Errorf("未知用户状态：%s", StatusOf(user, now))
	}
	body, contentType, err := r.Render()
	if err != nil {
		return Subscription{}, err
	}
	out := Subscription{Body: body, ContentType: contentType}
	planID := int64(0)
	if user.PlanID != nil {
		planID = *user.PlanID
	}
	encrypted, headers, applied, err := encryptSubscription(body, settings.Subscribe, user.ID, planID, query.UserAgent, query.IV)
	if err != nil {
		return Subscription{}, err
	}
	if applied {
		out.Body = encrypted
		out.ContentType = "text/plain; charset=utf-8"
		out.Headers = headers
	}
	return out, nil
}

func usageNotes(u *db.User, now time.Time) []string {
	notes := []string{"剩余流量：" + mailBytes(max(0, u.TrafficLimit-u.Upload-u.Download))}
	if u.NextResetAt != nil && u.NextResetAt.After(now) {
		notes = append(notes, fmt.Sprintf("距离下次重置：%d 天", int(math.Ceil(u.NextResetAt.Sub(now).Hours()/24))))
	}
	expire := "长期有效"
	if u.ExpiredAt != nil {
		expire = u.ExpiredAt.Local().Format(time.DateOnly)
	}
	return append(notes, "套餐到期："+expire)
}

// apply 把参数加到地址上，使客户端按同样的条件更新。
func (q SubscriptionQuery) apply(address string) string {
	params := url.Values{}
	if q.Types != "" {
		params.Set("types", q.Types)
	}
	if q.Filter != "" {
		params.Set("filter", q.Filter)
	}
	if address == "" || len(params) == 0 {
		return address
	}
	return address + "?" + params.Encode()
}

const maxFilterLength = 20

func (q SubscriptionQuery) filter(servers []db.Server) []db.Server {
	const separators = "|,｜，"
	split := func(s, separators string) (words []string) {
		for _, word := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return strings.ContainsRune(separators, r) }) {
			if word = strings.TrimSpace(word); word != "" {
				words = append(words, word)
			}
		}
		return words
	}
	// 名称和标签中可以有空格，协议中没有
	types, words := split(q.Types, separators+" "), split(q.Filter, separators)
	if slices.Contains(types, "all") {
		types = nil
	}
	if utf8.RuneCountInString(q.Filter) > maxFilterLength {
		words = nil
	}
	if len(types) == 0 && len(words) == 0 {
		return servers
	}
	protocols := make([]node.Protocol, len(types))
	for i, name := range types {
		protocols[i] = protocolAlias(name)
	}
	return slices.DeleteFunc(slices.Clone(servers), func(s db.Server) bool {
		matches := func(word string) bool {
			return strings.Contains(strings.ToLower(s.Name), word) ||
				slices.ContainsFunc(s.Tags, func(tag string) bool { return strings.EqualFold(tag, word) })
		}
		return len(types) > 0 && !slices.Contains(protocols, s.Protocol) || len(words) > 0 && !slices.ContainsFunc(words, matches)
	})
}

// protocolAlias 识别协议的其他常见名称。
func protocolAlias(name string) node.Protocol {
	switch name {
	case "hysteria2", "hy2":
		return node.Hysteria
	case "ss":
		return node.Shadowsocks
	case "v2ray":
		return node.VMess
	case "socks5":
		return node.Socks
	default:
		return node.Protocol(name)
	}
}
