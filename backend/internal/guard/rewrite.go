package guard

import (
	"strings"

	"goboard/internal/node"
	"goboard/internal/store/db"
)

// RewriteDomains replaces a server's connection address when the subscription
// request UA matches a domain rewrite rule. The original hostname is preserved
// in the client SNI / HTTP Host fields so TLS and WebSocket Host headers still
// validate after the connection address becomes an IP.
func RewriteDomains(servers []db.Server, rules []DomainRewriteRule, ua string) []db.Server {
	if len(servers) == 0 || len(rules) == 0 || strings.TrimSpace(ua) == "" {
		return servers
	}
	lowerUA := strings.ToLower(ua)
	matched := make([]DomainRewriteRule, 0, len(rules))
	for _, rule := range rules {
		if rule.UA == "" || rule.Domain == "" || rule.IP == "" {
			continue
		}
		if strings.Contains(lowerUA, strings.ToLower(rule.UA)) {
			matched = append(matched, rule)
		}
	}
	if len(matched) == 0 {
		return servers
	}
	out := make([]db.Server, len(servers))
	copy(out, servers)
	for i := range out {
		original := out[i].Host
		for _, rule := range matched {
			if strings.EqualFold(original, rule.Domain) {
				rewriteHost(&out[i], original, rule.IP)
			}
		}
	}
	return out
}

func rewriteHost(server *db.Server, original, target string) {
	if strings.EqualFold(original, target) {
		return
	}
	server.Host = target
	usesTLS := server.Config.UsesTLS(server.Protocol) || server.Config.TLSType == node.TLSReality
	if usesTLS && server.Client.SNI == "" {
		server.Client.SNI = original
	}
	switch server.Config.StreamType {
	case node.StreamWS, node.StreamHTTP, node.StreamH2:
		if server.Client.Host == "" {
			server.Client.Host = original
		}
	case node.StreamXHTTP:
		if server.Config.XHTTPSettings != nil && server.Config.XHTTPSettings.Host == "" {
			settings := *server.Config.XHTTPSettings
			settings.Host = original
			server.Config.XHTTPSettings = &settings
		}
	}
}
