package service

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"

	"goboard/internal/guard"
	"goboard/internal/httpx"
	"goboard/internal/node"
	"goboard/internal/store/db"
)

const maxExternalImportNodes = 500

// ExternalImportOptions apply to every node in a batch.
type ExternalImportOptions struct {
	GroupIDs      []int64
	PlanIDs       []int64
	NodeGroupID   *int64
	Show          bool
	HealthEnabled bool
	AllowPrivate  bool

	ProxyDNSURL      string
	ProxyURL         string
	DohConfURL       string
	DDNSEnabled      bool
	DDNSDomainSuffix string
	DDNSDomain       string
	DDNSUpdateURL    string
	CFAPIToken       string
	CFZoneID         string
	DDNSRecordType   string
	DDNSInterval     int32
}

// ExternalImportResult reports how many nodes were imported and which lines
// failed. The UI can show partial imports without rolling back successful ones.
type ExternalImportResult struct {
	Imported int      `json:"imported"`
	Skipped  int      `json:"skipped"`
	Errors   []string `json:"errors"`
}

// Import parses Clash YAML or newline-separated node links and saves each node.
func (s *ExternalNodes) Import(ctx context.Context, source, content string, opts ExternalImportOptions) (ExternalImportResult, error) {
	content = strings.TrimSpace(content)
	if content == "" {
		return ExternalImportResult{}, httpx.Invalid("导入内容不能为空")
	}
	source = strings.ToLower(strings.TrimSpace(source))
	var inputs []ExternalNodeInput
	var failures []string
	switch source {
	case "", "links", "uri", "uris":
		inputs, failures = parseExternalLinks(content)
	case "clash", "yaml":
		nodes, err := guard.ParseClash([]byte(content))
		if err != nil {
			return ExternalImportResult{}, httpx.Invalid(err.Error())
		}
		for i := range nodes {
			inputs = append(inputs, externalInputFromServer(&nodes[i]))
		}
	default:
		return ExternalImportResult{}, httpx.Invalid("导入格式只能是 clash 或 links")
	}
	if len(inputs) > maxExternalImportNodes {
		return ExternalImportResult{}, httpx.Invalid("单次最多导入 500 个节点")
	}
	if len(inputs) == 0 && len(failures) == 0 {
		return ExternalImportResult{}, httpx.Invalid("没有可导入的节点")
	}
	proxyDNS, err := normalizeExternalURLField("Proxy DNS (DoH)", opts.ProxyDNSURL, opts.AllowPrivate, 512)
	if err != nil {
		return ExternalImportResult{}, err
	}
	dohConf, err := normalizeExternalURLField("自动获取 DoH 的 .conf 链接", opts.DohConfURL, opts.AllowPrivate, 512)
	if err != nil {
		return ExternalImportResult{}, err
	}
	proxyURL, err := normalizeProxyPoolText(opts.ProxyURL)
	if err != nil {
		return ExternalImportResult{}, httpx.Invalid(strings.TrimSpace(err.Error()))
	}
	token := strings.TrimSpace(opts.CFAPIToken)
	if len(token) > 255 || strings.ContainsFunc(token, node.Unprintable) {
		return ExternalImportResult{}, httpx.Invalid("Cloudflare API Token 不正确")
	}
	zoneID := strings.TrimSpace(opts.CFZoneID)
	if len(zoneID) > 64 || strings.ContainsFunc(zoneID, node.Unprintable) {
		return ExternalImportResult{}, httpx.Invalid("Cloudflare Zone ID 不正确")
	}
	updateURL, err := normalizeExternalURLField("DDNS 更新地址", opts.DDNSUpdateURL, opts.AllowPrivate, 512)
	if err != nil {
		return ExternalImportResult{}, err
	}
	suffix, err := normalizeHostnameField("DDNS 主域名 / 后缀",
		strings.TrimLeft(strings.TrimSpace(opts.DDNSDomainSuffix), "."), true, false)
	if err != nil {
		return ExternalImportResult{}, err
	}
	exactDomain, err := normalizeHostnameField("DDNS 域名", opts.DDNSDomain, true, false)
	if err != nil {
		return ExternalImportResult{}, err
	}
	recordType := strings.ToLower(strings.TrimSpace(opts.DDNSRecordType))
	if recordType == "" {
		recordType = "v4"
	}
	if recordType != "v4" && recordType != "v6" && recordType != "both" {
		return ExternalImportResult{}, httpx.Invalid("DDNS 记录类型只能是 v4、v6 或 both")
	}
	interval := opts.DDNSInterval
	if interval == 0 {
		interval = 360
	}
	if interval < 1 || interval > 525600 {
		return ExternalImportResult{}, httpx.Invalid("DDNS 同步周期应在 1 到 525600 分钟之间")
	}
	if suffix == "" && exactDomain != "" && len(inputs) > 1 {
		// A full domain cannot be shared by several imported nodes without
		// overwriting the same A record. Treat it as the common suffix and
		// derive a unique per-node prefix instead.
		suffix = exactDomain
		exactDomain = ""
	}
	if opts.DDNSEnabled {
		if token == "" && updateURL == "" {
			return ExternalImportResult{}, httpx.Invalid("启用 DDNS 时必须配置 Cloudflare API Token 或更新地址")
		}
		if zoneID != "" && token == "" {
			return ExternalImportResult{}, httpx.Invalid("填写 Cloudflare Zone ID 时需要同时填写 API Token")
		}
		if suffix == "" && exactDomain == "" {
			return ExternalImportResult{}, httpx.Invalid("启用 DDNS 时必须填写 DDNS 主域名 / 后缀")
		}
		if len(suffix) > 200 {
			return ExternalImportResult{}, httpx.Invalid("DDNS 主域名 / 后缀过长")
		}
	}
	result := ExternalImportResult{Errors: failures}
	usedDDNSDomains := make(map[string]struct{}, len(inputs))
	for i := range inputs {
		input := inputs[i]
		// Provider-supplied labels are cosmetic. Keep the import usable instead
		// of rejecting the whole batch for a name longer than the DB column.
		input.Name = truncateRunes(strings.TrimSpace(input.Name), 255)
		input.GroupIDs = append([]int64{}, opts.GroupIDs...)
		input.PlanIDs = append([]int64{}, opts.PlanIDs...)
		input.NodeGroupID = opts.NodeGroupID
		input.Show = opts.Show
		input.HealthEnabled = opts.HealthEnabled
		input.AllowPrivate = opts.AllowPrivate
		input.ProxyDNSURL = proxyDNS
		input.DohConfURL = dohConf
		input.ProxyURL = proxyURL
		input.CFAPIToken = token
		input.CFZoneID = zoneID
		input.DDNSUpdateURL = updateURL
		input.DDNSRecordType = recordType
		input.DDNSInterval = interval
		if opts.DDNSEnabled {
			if source, ok := externalImportSourceDomain(input.Host); ok {
				domain := ""
				switch {
				case suffix != "":
					domain = externalImportDDNSDomain(source, input.Name, suffix, i, usedDDNSDomains)
				case exactDomain != "":
					domain = exactDomain
				}
				if domain != "" {
					input.DDNSEnabled = true
					input.DDNSDomain = domain
					input.DDNSSourceDomain = source
				}
			}
		}
		if _, err := s.Save(ctx, 0, input); err != nil {
			result.Skipped++
			if len(result.Errors) < 100 {
				result.Errors = append(result.Errors, input.Name+": "+httpx.Text(err))
			}
			continue
		}
		result.Imported++
	}
	if result.Imported == 0 && len(result.Errors) == 0 {
		return result, errors.New("没有节点被导入")
	}
	return result, nil
}

func externalInputFromServer(server *db.Server) ExternalNodeInput {
	return ExternalNodeInput{
		Name: server.Name, Protocol: server.Protocol, Host: server.Host, Port: server.Port,
		Config: server.Config, Client: externalClientFromNode(server.Client),
		Show: true, HealthEnabled: true,
	}
}

// externalImportSourceDomain derives the DDNS source domain from the imported
// node host. IP addresses cannot be used as a DDNS source domain.
func externalImportSourceDomain(host string) (string, bool) {
	host, err := normalizeHostnameField("DDNS 来源域名", host, true, true)
	if err != nil || host == "" {
		return "", false
	}
	if net.ParseIP(strings.Trim(host, "[]")) != nil {
		return "", false
	}
	return host, true
}

func externalImportDDNSLabel(raw string) string {
	raw = strings.ToLower(strings.TrimSpace(raw))
	var b strings.Builder
	lastDash := false
	for _, r := range raw {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			lastDash = false
		case b.Len() > 0 && !lastDash:
			b.WriteByte('-')
			lastDash = true
		}
	}
	label := strings.Trim(b.String(), "-")
	if len(label) > 63 {
		label = strings.Trim(label[:63], "-")
	}
	return label
}

func externalImportDDNSCandidate(label, suffix string, n int) string {
	extra := ""
	if n > 1 {
		extra = fmt.Sprintf("-%d", n)
	}
	maxLabel := 63 - len(extra)
	if maxTotal := 253 - len(suffix) - 1 - len(extra); maxTotal < maxLabel {
		maxLabel = maxTotal
	}
	if maxLabel < 1 {
		maxLabel = 1
	}
	if len(label) > maxLabel {
		label = strings.Trim(label[:maxLabel], "-")
	}
	if label == "" {
		label = "n"
	}
	return label + extra + "." + suffix
}

func externalImportDDNSDomain(source, name, suffix string, index int, used map[string]struct{}) string {
	label := ""
	if i := strings.IndexByte(source, '.'); i > 0 {
		label = externalImportDDNSLabel(source[:i])
	} else {
		label = externalImportDDNSLabel(source)
	}
	if label == "" {
		label = externalImportDDNSLabel(name)
	}
	if label == "" {
		label = fmt.Sprintf("node-%d", index+1)
	}
	for n := 1; ; n++ {
		domain := externalImportDDNSCandidate(label, suffix, n)
		if _, exists := used[domain]; exists {
			continue
		}
		used[domain] = struct{}{}
		return domain
	}
}
