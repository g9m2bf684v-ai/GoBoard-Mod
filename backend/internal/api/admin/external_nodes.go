package admin

import (
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"goboard/internal/httpx"
	"goboard/internal/service"
)

func (h *Handler) listExternalNodes(c *gin.Context) (any, error) {
	return h.ExternalNodes.List(c.Request.Context())
}

func (h *Handler) healthExternalNodes(c *gin.Context) (any, error) {
	return h.ExternalNodes.HealthItems(c.Request.Context(), c.Query("filter"))
}

func (h *Handler) externalDDNSHistory(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	limit := 0
	if raw := c.Query("limit"); raw != "" {
		if limit, err = strconv.Atoi(raw); err != nil || limit <= 0 {
			return nil, httpx.ErrBadRequest
		}
	}
	return h.ExternalNodes.DDNSIPHistory(c.Request.Context(), id, limit)
}

func (h *Handler) getExternalNode(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	return h.ExternalNodes.Get(c.Request.Context(), id)
}

func (h *Handler) createExternalNode(c *gin.Context) (any, error) {
	in, err := httpx.Bind[service.ExternalNodeInput](c)
	if err != nil {
		return nil, err
	}
	return h.ExternalNodes.Save(c.Request.Context(), 0, in)
}

func (h *Handler) updateExternalNode(c *gin.Context) (any, error) {
	id, in, err := bindWithID[service.ExternalNodeInput](c)
	if err != nil {
		return nil, err
	}
	return h.ExternalNodes.Save(c.Request.Context(), id, in)
}

func (h *Handler) deleteExternalNode(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	return nil, h.ExternalNodes.Delete(c.Request.Context(), id)
}

func (h *Handler) showExternalNode(c *gin.Context) (any, error) {
	id, in, err := bindWithID[struct {
		Show bool `json:"show"`
	}](c)
	if err != nil {
		return nil, err
	}
	return nil, h.ExternalNodes.SetShow(c.Request.Context(), id, in.Show)
}

func (h *Handler) syncExternalNode(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	if err := h.ExternalNodes.SyncDDNSNow(c.Request.Context(), id); err != nil {
		return nil, err
	}
	return true, nil
}

func (h *Handler) healthExternalNode(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	if err := h.ExternalNodes.CheckHealthNow(c.Request.Context(), id); err != nil {
		return nil, err
	}
	return true, nil
}

func (h *Handler) batchSyncExternalNodes(c *gin.Context) (any, error) {
	in, err := httpx.Bind[struct {
		IDs []int64 `json:"ids"`
	}](c)
	if err != nil {
		return nil, err
	}
	return h.ExternalNodes.BatchSyncDDNS(c.Request.Context(), in.IDs)
}

func (h *Handler) batchShowExternalNodes(c *gin.Context) (any, error) {
	in, err := httpx.Bind[struct {
		IDs  []int64 `json:"ids"`
		Show bool    `json:"show"`
	}](c)
	if err != nil {
		return nil, err
	}
	n, err := h.ExternalNodes.BatchSetShow(c.Request.Context(), in.IDs, in.Show)
	if err != nil {
		return nil, err
	}
	return map[string]any{"updated": n}, nil
}

func (h *Handler) batchGroupExternalNodes(c *gin.Context) (any, error) {
	in, err := httpx.Bind[struct {
		IDs         []int64 `json:"ids"`
		NodeGroupID *int64  `json:"node_group_id"`
	}](c)
	if err != nil {
		return nil, err
	}
	n, err := h.ExternalNodes.BatchSetNodeGroup(c.Request.Context(), in.IDs, in.NodeGroupID)
	if err != nil {
		return nil, err
	}
	return map[string]any{"updated": n}, nil
}

func (h *Handler) batchGroupsExternalNodes(c *gin.Context) (any, error) {
	in, err := httpx.Bind[struct {
		IDs      []int64 `json:"ids"`
		GroupIDs []int64 `json:"group_ids"`
	}](c)
	if err != nil {
		return nil, err
	}
	n, err := h.ExternalNodes.BatchSetGroups(c.Request.Context(), in.IDs, in.GroupIDs)
	if err != nil {
		return nil, err
	}
	return map[string]any{"updated": n}, nil
}

func (h *Handler) batchProxyExternalNodes(c *gin.Context) (any, error) {
	in, err := httpx.Bind[struct {
		IDs      []int64 `json:"ids"`
		ProxyURL string  `json:"proxy_url"`
	}](c)
	if err != nil {
		return nil, err
	}
	n, err := h.ExternalNodes.BatchSetProxyURL(c.Request.Context(), in.IDs, in.ProxyURL)
	if err != nil {
		return nil, err
	}
	return map[string]any{"updated": n}, nil
}

func (h *Handler) batchDeleteExternalNodes(c *gin.Context) (any, error) {
	in, err := httpx.Bind[struct {
		IDs []int64 `json:"ids"`
	}](c)
	if err != nil {
		return nil, err
	}
	n, err := h.ExternalNodes.BatchDelete(c.Request.Context(), in.IDs)
	if err != nil {
		return nil, err
	}
	return map[string]any{"deleted": n}, nil
}

func (h *Handler) testExternalNodeProxy(c *gin.Context) (any, error) {
	in, err := httpx.Bind[service.ExternalProxyTestInput](c)
	if err != nil {
		return nil, err
	}
	return h.ExternalNodes.TestProxy(c.Request.Context(), in)
}

// externalBatchBool accepts either the GoBoard boolean form or the legacy
// YouyiBoard 0/1 integer form for bulk DDNS enable/disable.
type externalBatchBool bool

func (v *externalBatchBool) UnmarshalJSON(data []byte) error {
	switch strings.TrimSpace(string(data)) {
	case "true", "1":
		*v = true
	case "false", "0":
		*v = false
	default:
		return httpx.Invalid("ddns_enabled 只能是 true/false 或 1/0")
	}
	return nil
}

func updatedExternalCount(n int64) any {
	return map[string]any{"updated": n}
}

func (h *Handler) batchDDNSEnabledExternalNodes(c *gin.Context) (any, error) {
	in, err := httpx.Bind[struct {
		IDs         []int64            `json:"ids"`
		DDNSEnabled *externalBatchBool `json:"ddns_enabled"`
	}](c)
	if err != nil {
		return nil, err
	}
	if in.DDNSEnabled == nil {
		return nil, httpx.Invalid("请选择启用或禁用 Cloudflare DDNS")
	}
	n, err := h.ExternalNodes.BatchSetDDNSEnabled(c.Request.Context(), in.IDs, bool(*in.DDNSEnabled))
	if err != nil {
		return nil, err
	}
	return updatedExternalCount(n), nil
}

func (h *Handler) batchIntervalExternalNodes(c *gin.Context) (any, error) {
	in, err := httpx.Bind[struct {
		IDs               []int64 `json:"ids"`
		DDNSInterval      *int    `json:"ddns_interval"`
		HealthInterval    *int    `json:"health_interval"`
		DDNSCheckInterval *int    `json:"ddns_check_interval"`
	}](c)
	if err != nil {
		return nil, err
	}
	if in.HealthInterval != nil && in.DDNSCheckInterval != nil &&
		*in.HealthInterval != *in.DDNSCheckInterval {
		return nil, httpx.Invalid("health_interval 与 ddns_check_interval 不一致")
	}
	health := in.HealthInterval
	if health == nil {
		health = in.DDNSCheckInterval
	}
	if in.DDNSInterval == nil && health == nil {
		return nil, httpx.Invalid("请填写 DDNS 同步周期或健康检查周期")
	}
	n, err := h.ExternalNodes.BatchSetIntervals(c.Request.Context(), in.IDs, in.DDNSInterval, health)
	if err != nil {
		return nil, err
	}
	return updatedExternalCount(n), nil
}

func (h *Handler) batchRecordTypeExternalNodes(c *gin.Context) (any, error) {
	in, err := httpx.Bind[struct {
		IDs            []int64 `json:"ids"`
		DDNSRecordType string  `json:"ddns_record_type"`
	}](c)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(in.DDNSRecordType) == "" {
		return nil, httpx.Invalid("请选择 DDNS 记录类型")
	}
	n, err := h.ExternalNodes.BatchSetRecordType(c.Request.Context(), in.IDs, in.DDNSRecordType)
	if err != nil {
		return nil, err
	}
	return updatedExternalCount(n), nil
}

func (h *Handler) batchHealthModeExternalNodes(c *gin.Context) (any, error) {
	in, err := httpx.Bind[struct {
		IDs            []int64 `json:"ids"`
		HealthMode     *string `json:"health_mode"`
		DDNSHealthMode *string `json:"ddns_health_mode"`
	}](c)
	if err != nil {
		return nil, err
	}
	if in.HealthMode != nil && in.DDNSHealthMode != nil &&
		strings.TrimSpace(*in.HealthMode) != strings.TrimSpace(*in.DDNSHealthMode) {
		return nil, httpx.Invalid("health_mode 与 ddns_health_mode 不一致")
	}
	mode := ""
	if in.HealthMode != nil {
		mode = *in.HealthMode
	} else if in.DDNSHealthMode != nil {
		mode = *in.DDNSHealthMode
	}
	if strings.TrimSpace(mode) == "" {
		return nil, httpx.Invalid("请选择检测方式")
	}
	n, err := h.ExternalNodes.BatchSetHealthMode(c.Request.Context(), in.IDs, mode)
	if err != nil {
		return nil, err
	}
	return updatedExternalCount(n), nil
}

func (h *Handler) batchDoHExternalNodes(c *gin.Context) (any, error) {
	in, err := httpx.Bind[struct {
		IDs            []int64 `json:"ids"`
		ProxyDNSURL    *string `json:"proxy_dns_url"`
		ProxyDNSServer *string `json:"proxy_dns_server"`
		DohConfURL     *string `json:"doh_conf_url"`
		DDNSUpdateURL  *string `json:"ddns_update_url"`
	}](c)
	if err != nil {
		return nil, err
	}
	if in.ProxyDNSURL != nil && in.ProxyDNSServer != nil &&
		strings.TrimSpace(*in.ProxyDNSURL) != strings.TrimSpace(*in.ProxyDNSServer) {
		return nil, httpx.Invalid("proxy_dns_url 与 proxy_dns_server 不一致")
	}
	proxy := in.ProxyDNSURL
	if proxy == nil {
		proxy = in.ProxyDNSServer
	}
	n, err := h.ExternalNodes.BatchSetDoH(c.Request.Context(), in.IDs, proxy, in.DohConfURL, in.DDNSUpdateURL)
	if err != nil {
		return nil, err
	}
	return updatedExternalCount(n), nil
}

func (h *Handler) batchCFExternalNodes(c *gin.Context) (any, error) {
	in, err := httpx.Bind[struct {
		IDs             []int64 `json:"ids"`
		CFAPIToken      string  `json:"cf_api_token"`
		CFZoneID        string  `json:"cf_zone_id"`
		CFAPITokenClear bool    `json:"cf_api_token_clear"`
	}](c)
	if err != nil {
		return nil, err
	}
	n, err := h.ExternalNodes.BatchSetCF(c.Request.Context(), in.IDs, in.CFAPIToken, in.CFAPITokenClear, in.CFZoneID)
	if err != nil {
		return nil, err
	}
	return updatedExternalCount(n), nil
}
