package admin

import (
	"strings"

	"github.com/gin-gonic/gin"

	"goboard/internal/httpx"
	"goboard/internal/service"
)

func (h *Handler) listExternalNodeGroups(c *gin.Context) (any, error) {
	return h.ExternalNodes.ListGroups(c.Request.Context())
}

func (h *Handler) createExternalNodeGroup(c *gin.Context) (any, error) {
	in, err := httpx.Bind[struct {
		Name string `json:"name"`
		Sort int32  `json:"sort"`
	}](c)
	if err != nil {
		return nil, err
	}
	return h.ExternalNodes.SaveGroup(c.Request.Context(), 0, in.Name, in.Sort)
}

func (h *Handler) updateExternalNodeGroup(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	in, err := httpx.Bind[struct {
		Name string `json:"name"`
		Sort int32  `json:"sort"`
	}](c)
	if err != nil {
		return nil, err
	}
	return h.ExternalNodes.SaveGroup(c.Request.Context(), id, in.Name, in.Sort)
}

func (h *Handler) deleteExternalNodeGroup(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	return nil, h.ExternalNodes.DeleteGroup(c.Request.Context(), id)
}

func (h *Handler) importExternalNodes(c *gin.Context) (any, error) {
	in, err := httpx.Bind[struct {
		Source           string             `json:"source"`
		Content          string             `json:"content"`
		GroupIDs         []int64            `json:"group_ids"`
		PlanIDs          []int64            `json:"plan_ids"`
		NodeGroupID      *int64             `json:"node_group_id"`
		Show             *bool              `json:"show"`
		HealthEnabled    *bool              `json:"health_enabled"`
		AllowPrivate     *bool              `json:"allow_private"`
		ProxyDNSURL      string             `json:"proxy_dns_url"`
		ProxyDNS         string             `json:"proxy_dns"`
		DohURL           string             `json:"doh_url"`
		ProxyDNSServer   string             `json:"proxy_dns_server"`
		ProxyURL         string             `json:"proxy_url"`
		ProxyPool        string             `json:"proxy_pool"`
		ProxyDNSSocks5   string             `json:"proxy_dns_socks5"`
		DohConfURL       string             `json:"doh_conf_url"`
		DDNSEnabled      *externalBatchBool `json:"ddns_enabled"`
		DDNSDomainSuffix string             `json:"ddns_domain_suffix"`
		DDNSSuffix       string             `json:"ddns_suffix"`
		DDNSDomain       string             `json:"ddns_domain"`
		DDNSUpdateURL    string             `json:"ddns_update_url"`
		CFAPIToken       string             `json:"cf_api_token"`
		CFZoneID         string             `json:"cf_zone_id"`
		DDNSRecordType   string             `json:"ddns_record_type"`
		DDNSInterval     *int32             `json:"ddns_interval"`
	}](c)
	if err != nil {
		return nil, err
	}
	show, health, allowPrivate := true, true, false
	if in.Show != nil {
		show = *in.Show
	}
	if in.HealthEnabled != nil {
		health = *in.HealthEnabled
	}
	if in.AllowPrivate != nil {
		allowPrivate = *in.AllowPrivate
	}
	ddnsEnabled := false
	if in.DDNSEnabled != nil {
		ddnsEnabled = bool(*in.DDNSEnabled)
	}
	ddnsInterval := int32(0)
	if in.DDNSInterval != nil {
		ddnsInterval = *in.DDNSInterval
	}
	return h.ExternalNodes.Import(c.Request.Context(), in.Source, in.Content, service.ExternalImportOptions{
		GroupIDs: in.GroupIDs, PlanIDs: in.PlanIDs, NodeGroupID: in.NodeGroupID,
		Show: show, HealthEnabled: health, AllowPrivate: allowPrivate,
		ProxyDNSURL:      firstNonEmptyString(in.ProxyDNSURL, in.ProxyDNS, in.DohURL, in.ProxyDNSServer),
		ProxyURL:         firstNonEmptyString(in.ProxyURL, in.ProxyPool, in.ProxyDNSSocks5),
		DohConfURL:       strings.TrimSpace(in.DohConfURL),
		DDNSEnabled:      ddnsEnabled,
		DDNSDomainSuffix: firstNonEmptyString(in.DDNSDomainSuffix, in.DDNSSuffix),
		DDNSDomain:       strings.TrimSpace(in.DDNSDomain),
		DDNSUpdateURL:    strings.TrimSpace(in.DDNSUpdateURL),
		CFAPIToken:       strings.TrimSpace(in.CFAPIToken),
		CFZoneID:         strings.TrimSpace(in.CFZoneID),
		DDNSRecordType:   strings.TrimSpace(in.DDNSRecordType),
		DDNSInterval:     ddnsInterval,
	})
}

func firstNonEmptyString(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}
