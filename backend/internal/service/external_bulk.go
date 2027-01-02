package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/netip"
	"strings"
	"sync"

	"goboard/internal/httpx"
	"goboard/internal/node"
	"goboard/internal/publicnet"
	"goboard/internal/store/db"
)

const maxExternalBatchIDs = 1000

type ExternalBatchSyncResult struct {
	Synced int      `json:"synced"`
	Failed int      `json:"failed"`
	Errors []string `json:"errors"`
}

func normalizeExternalIDs(ids []int64) ([]int64, error) {
	seen := map[int64]bool{}
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id <= 0 {
			return nil, httpx.Invalid("外部节点 ID 不正确")
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
		if len(out) > maxExternalBatchIDs {
			return nil, httpx.Invalidf("单次最多操作 %d 个外部节点", maxExternalBatchIDs)
		}
	}
	if len(out) == 0 {
		return nil, httpx.Invalid("请选择要操作的外部节点")
	}
	return out, nil
}

func externalIDArgs(ids []int64) []any {
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	return args
}

// BatchSyncDDNS refreshes DDNS/DoH for every selected node. Failures are
// reported per node so one broken node does not abort the rest of the batch.
func (s *ExternalNodes) BatchSyncDDNS(ctx context.Context, ids []int64) (ExternalBatchSyncResult, error) {
	ids, err := normalizeExternalIDs(ids)
	if err != nil {
		return ExternalBatchSyncResult{}, err
	}
	result := ExternalBatchSyncResult{Errors: []string{}}
	errs := make([]string, len(ids))
	ok := make([]bool, len(ids))
	var wg sync.WaitGroup
	sem := make(chan struct{}, 4)
	for i, id := range ids {
		wg.Add(1)
		sem <- struct{}{}
		go func(index int, id int64) {
			defer wg.Done()
			defer func() { <-sem }()
			if syncErr := s.SyncDDNSNow(ctx, id); syncErr != nil {
				errs[index] = fmt.Sprintf("#%d: %s", id, httpx.Text(syncErr))
				return
			}
			ok[index] = true
		}(i, id)
	}
	wg.Wait()
	for i := range ids {
		if ok[i] {
			result.Synced++
		} else {
			result.Failed++
			if errs[i] != "" && len(result.Errors) < 100 {
				result.Errors = append(result.Errors, errs[i])
			}
		}
	}
	return result, nil
}

func (s *ExternalNodes) BatchSetShow(ctx context.Context, ids []int64, show bool) (int64, error) {
	ids, err := normalizeExternalIDs(ids)
	if err != nil {
		return 0, err
	}
	args := append([]any{show}, externalIDArgs(ids)...)
	res, err := s.store.DB.ExecContext(ctx,
		`UPDATE v2_server_external SET visible = ? WHERE id IN (`+placeholders(len(ids))+`)`, args...)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}
	s.invalidateSnapshot()
	return n, nil
}

func (s *ExternalNodes) BatchSetNodeGroup(ctx context.Context, ids []int64, nodeGroupID *int64) (int64, error) {
	ids, err := normalizeExternalIDs(ids)
	if err != nil {
		return 0, err
	}
	if nodeGroupID != nil {
		if *nodeGroupID <= 0 {
			return 0, httpx.Invalid("外部节点分组不正确")
		}
		var count int
		if err := s.store.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM v2_external_node_group WHERE id = ?`, *nodeGroupID).Scan(&count); err != nil {
			return 0, err
		}
		if count == 0 {
			return 0, httpx.Invalid("外部节点分组不存在")
		}
	}
	args := append([]any{nodeGroupID}, externalIDArgs(ids)...)
	res, err := s.store.DB.ExecContext(ctx,
		`UPDATE v2_server_external SET node_group_id = ? WHERE id IN (`+placeholders(len(ids))+`)`, args...)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}
	s.invalidateSnapshot()
	return n, nil
}

func validateExternalGroupList(ctx context.Context, s *ExternalNodes, ids []int64) ([]int64, error) {
	unique := map[int64]bool{}
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id <= 0 {
			return nil, httpx.Invalid("权限组不正确")
		}
		if unique[id] {
			continue
		}
		unique[id] = true
		out = append(out, id)
		if len(out) > 1000 {
			return nil, httpx.Invalid("权限组最多选择 1000 个")
		}
	}
	if len(out) == 0 {
		return out, nil
	}
	args := make([]any, len(out))
	for i, id := range out {
		args[i] = id
	}
	var count int
	if err := s.store.DB.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM server_group WHERE id IN (`+placeholders(len(args))+`)`, args...).Scan(&count); err != nil {
		return nil, err
	}
	if count != len(out) {
		return nil, httpx.Invalid("权限组不存在")
	}
	return out, nil
}

func (s *ExternalNodes) BatchSetGroups(ctx context.Context, ids, groupIDs []int64) (int64, error) {
	ids, err := normalizeExternalIDs(ids)
	if err != nil {
		return 0, err
	}
	groups, err := validateExternalGroupList(ctx, s, groupIDs)
	if err != nil {
		return 0, err
	}
	raw, err := json.Marshal(groups)
	if err != nil {
		return 0, err
	}
	args := append([]any{string(raw)}, externalIDArgs(ids)...)
	res, err := s.store.DB.ExecContext(ctx,
		`UPDATE v2_server_external SET group_ids = ? WHERE id IN (`+placeholders(len(ids))+`)`, args...)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}
	s.invalidateSnapshot()
	return n, nil
}

func (s *ExternalNodes) BatchSetProxyURL(ctx context.Context, ids []int64, proxyURL string) (int64, error) {
	ids, err := normalizeExternalIDs(ids)
	if err != nil {
		return 0, err
	}
	proxyURL, err = normalizeProxyPoolText(proxyURL)
	if err != nil {
		return 0, httpx.Invalid(strings.TrimSpace(err.Error()))
	}
	args := append([]any{proxyURL}, externalIDArgs(ids)...)
	res, err := s.store.DB.ExecContext(ctx,
		`UPDATE v2_server_external SET proxy_url = ? WHERE id IN (`+placeholders(len(ids))+`)`, args...)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}
	for _, id := range ids {
		s.forgetPoolState(id)
	}
	s.invalidateProxySubscriptions(proxyURL)
	s.invalidateSnapshot()
	return n, nil
}

func (s *ExternalNodes) BatchDelete(ctx context.Context, ids []int64) (int64, error) {
	ids, err := normalizeExternalIDs(ids)
	if err != nil {
		return 0, err
	}
	res, err := s.store.DB.ExecContext(ctx,
		`DELETE FROM v2_server_external WHERE id IN (`+placeholders(len(ids))+`)`, externalIDArgs(ids)...)
	if err != nil {
		return 0, err
	}
	count, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}
	for _, id := range ids {
		s.locks.forget(id)
		s.forgetPoolState(id)
	}
	s.invalidateSnapshot()
	return count, nil
}

// runBulkTx validates that every selected node still exists and performs the
// whole bulk write in one transaction. The snapshot is invalidated only after
// the transaction commits, so subscription responses cannot observe a partial
// update and cannot keep serving stale data after a successful commit.
func (s *ExternalNodes) runBulkTx(ctx context.Context, ids []int64, fn func(*sql.Tx) (int64, error)) (int64, error) {
	args := externalIDArgs(ids)
	var updated int64
	err := s.store.Tx(ctx, func(tx *sql.Tx, _ *db.Queries) error {
		var found int
		if err := tx.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM v2_server_external WHERE id IN (`+placeholders(len(ids))+`)`,
			args...).Scan(&found); err != nil {
			return err
		}
		if found != len(ids) {
			return httpx.Invalid("部分外部节点不存在")
		}
		n, err := fn(tx)
		if err != nil {
			return err
		}
		updated = n
		return nil
	})
	if err != nil {
		return 0, err
	}
	s.invalidateSnapshot()
	return updated, nil
}

func bulkUpdateQuery(set string, ids []int64, values ...any) (string, []any) {
	args := make([]any, 0, len(values)+len(ids))
	args = append(args, values...)
	args = append(args, externalIDArgs(ids)...)
	return `UPDATE v2_server_external SET ` + set + ` WHERE id IN (` + placeholders(len(ids)) + `)`, args
}

func normalizeBulkExternalURL(label, raw string) (string, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return "", nil
	}
	u := parseURL(&value)
	if u == nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return "", httpx.Invalidf("%s应为有效的网址", label)
	}
	if u.Scheme != "https" {
		return "", httpx.Invalidf("%s必须使用 HTTPS", label)
	}
	if len([]rune(value)) > 512 {
		return "", httpx.Invalidf("%s不能超过 512 个字符", label)
	}
	host := strings.ToLower(u.Hostname())
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return "", httpx.Invalidf("%s不能指向本机地址", label)
	}
	if addr, err := netip.ParseAddr(host); err == nil && !publicnet.Allowed(addr.Unmap()) {
		return "", httpx.Invalidf("%s不能指向内网地址", label)
	}
	return value, nil
}

func normalizeBulkHealthMode(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "url", "url_test", "http":
		return "url", nil
	case "icmp":
		return "icmp", nil
	case "tcp":
		return "tcp", nil
	default:
		return "", httpx.Invalid("检测方式只能是 URL、ICMP 或 TCP")
	}
}

func normalizeBulkRecordType(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "v4":
		return "v4", nil
	case "v6":
		return "v6", nil
	case "both":
		return "both", nil
	default:
		return "", httpx.Invalid("DDNS 记录类型只能是 v4、v6 或 both")
	}
}

func validateBulkCFToken(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == externalCFTokenMask {
		return "", nil
	}
	if len(raw) > 255 || strings.ContainsFunc(raw, node.Unprintable) {
		return "", httpx.Invalid("Cloudflare API Token 不正确")
	}
	return raw, nil
}

func validateBulkCFZoneID(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	if len(raw) > 64 || strings.ContainsFunc(raw, node.Unprintable) {
		return "", httpx.Invalid("Cloudflare Zone ID 不正确")
	}
	return raw, nil
}

func (s *ExternalNodes) BatchSetDDNSEnabled(ctx context.Context, ids []int64, enabled bool) (int64, error) {
	ids, err := normalizeExternalIDs(ids)
	if err != nil {
		return 0, err
	}
	if !enabled {
		query, args := bulkUpdateQuery(`ddns_enabled = ?`, ids, enabled)
		return s.runBulkTx(ctx, ids, func(tx *sql.Tx) (int64, error) {
			res, err := tx.ExecContext(ctx, query, args...)
			if err != nil {
				return 0, err
			}
			return res.RowsAffected()
		})
	}
	return s.runBulkTx(ctx, ids, func(tx *sql.Tx) (int64, error) {
		var invalid int
		if err := tx.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM v2_server_external WHERE id IN (`+placeholders(len(ids))+`)
			 AND (ddns_domain = '' OR ddns_source_domain = '' OR (ddns_update_url = '' AND cf_api_token = ''))`,
			externalIDArgs(ids)...).Scan(&invalid); err != nil {
			return 0, err
		}
		if invalid > 0 {
			return 0, httpx.Invalid("启用 Cloudflare DDNS 需要为每个节点填写 DDNS 域名、来源域名，以及 Cloudflare API Token 或更新地址")
		}
		query, args := bulkUpdateQuery(`ddns_enabled = ?`, ids, true)
		res, err := tx.ExecContext(ctx, query, args...)
		if err != nil {
			return 0, err
		}
		return res.RowsAffected()
	})
}

func (s *ExternalNodes) BatchSetIntervals(ctx context.Context, ids []int64, ddnsInterval, healthInterval *int) (int64, error) {
	if ddnsInterval == nil && healthInterval == nil {
		return 0, httpx.Invalid("请填写同步周期或健康检查周期")
	}
	ids, err := normalizeExternalIDs(ids)
	if err != nil {
		return 0, err
	}
	sets := make([]string, 0, 2)
	values := make([]any, 0, 2)
	if ddnsInterval != nil {
		if *ddnsInterval < 1 || *ddnsInterval > 525600 {
			return 0, httpx.Invalid("DDNS 同步周期应在 1 到 525600 分钟之间")
		}
		sets = append(sets, "ddns_interval = ?")
		values = append(values, *ddnsInterval)
	}
	if healthInterval != nil {
		if *healthInterval < 15 || *healthInterval > 3600 {
			return 0, httpx.Invalid("健康检查周期应在 15 到 3600 秒之间")
		}
		sets = append(sets, "health_interval = ?")
		values = append(values, *healthInterval)
	}
	query, args := bulkUpdateQuery(strings.Join(sets, ", "), ids, values...)
	return s.runBulkTx(ctx, ids, func(tx *sql.Tx) (int64, error) {
		res, err := tx.ExecContext(ctx, query, args...)
		if err != nil {
			return 0, err
		}
		return res.RowsAffected()
	})
}

func (s *ExternalNodes) BatchSetDDNSInterval(ctx context.Context, ids []int64, interval int) (int64, error) {
	return s.BatchSetIntervals(ctx, ids, &interval, nil)
}

func (s *ExternalNodes) BatchSetHealthInterval(ctx context.Context, ids []int64, interval int) (int64, error) {
	return s.BatchSetIntervals(ctx, ids, nil, &interval)
}

func (s *ExternalNodes) BatchSetRecordType(ctx context.Context, ids []int64, recordType string) (int64, error) {
	normalized, err := normalizeBulkRecordType(recordType)
	if err != nil {
		return 0, err
	}
	ids, err = normalizeExternalIDs(ids)
	if err != nil {
		return 0, err
	}
	query, args := bulkUpdateQuery(`ddns_record_type = ?`, ids, normalized)
	return s.runBulkTx(ctx, ids, func(tx *sql.Tx) (int64, error) {
		res, err := tx.ExecContext(ctx, query, args...)
		if err != nil {
			return 0, err
		}
		return res.RowsAffected()
	})
}

func (s *ExternalNodes) BatchSetHealthMode(ctx context.Context, ids []int64, mode string) (int64, error) {
	normalized, err := normalizeBulkHealthMode(mode)
	if err != nil {
		return 0, err
	}
	ids, err = normalizeExternalIDs(ids)
	if err != nil {
		return 0, err
	}
	query, args := bulkUpdateQuery(`health_mode = ?`, ids, normalized)
	return s.runBulkTx(ctx, ids, func(tx *sql.Tx) (int64, error) {
		res, err := tx.ExecContext(ctx, query, args...)
		if err != nil {
			return 0, err
		}
		return res.RowsAffected()
	})
}

// BatchSetDoH updates the DoH / .conf / generic update URLs. A nil pointer
// means "leave unchanged"; an empty string deliberately clears that field.
func (s *ExternalNodes) BatchSetDoH(ctx context.Context, ids []int64, proxyDNSURL, dohConfURL, updateURL *string) (int64, error) {
	if proxyDNSURL == nil && dohConfURL == nil && updateURL == nil {
		return 0, httpx.Invalid("请至少填写 DoH URL、.conf 链接或 Update URL 中的一项")
	}
	sets := make([]string, 0, 3)
	values := make([]any, 0, 3)
	if proxyDNSURL != nil {
		value, err := normalizeBulkExternalURL("Proxy DNS (DoH)", *proxyDNSURL)
		if err != nil {
			return 0, err
		}
		sets = append(sets, "proxy_dns_url = ?")
		values = append(values, value)
	}
	if dohConfURL != nil {
		value, err := normalizeBulkExternalURL("自动获取 DoH 的 .conf 链接", *dohConfURL)
		if err != nil {
			return 0, err
		}
		sets = append(sets, "doh_conf_url = ?")
		values = append(values, value)
	}
	if updateURL != nil {
		value, err := normalizeBulkExternalURL("备用 DDNS 更新地址", *updateURL)
		if err != nil {
			return 0, err
		}
		sets = append(sets, "ddns_update_url = ?")
		values = append(values, value)
	}
	ids, err := normalizeExternalIDs(ids)
	if err != nil {
		return 0, err
	}
	query, args := bulkUpdateQuery(strings.Join(sets, ", "), ids, values...)
	return s.runBulkTx(ctx, ids, func(tx *sql.Tx) (int64, error) {
		res, err := tx.ExecContext(ctx, query, args...)
		if err != nil {
			return 0, err
		}
		return res.RowsAffected()
	})
}

// BatchSetCF updates Cloudflare credentials. An empty token without clear keeps
// each node's existing token; an empty zone keeps the existing zone. The token
// and zone are never returned to the caller.
func (s *ExternalNodes) BatchSetCF(ctx context.Context, ids []int64, token string, tokenClear bool, zoneID string) (int64, error) {
	token, err := validateBulkCFToken(token)
	if err != nil {
		return 0, err
	}
	zoneID, err = validateBulkCFZoneID(zoneID)
	if err != nil {
		return 0, err
	}
	sets := make([]string, 0, 2)
	values := make([]any, 0, 2)
	if tokenClear {
		sets = append(sets, "cf_api_token = ''")
	} else if token != "" {
		sets = append(sets, "cf_api_token = ?")
		values = append(values, token)
	}
	if zoneID != "" {
		sets = append(sets, "cf_zone_id = ?")
		values = append(values, zoneID)
	}
	if len(sets) == 0 {
		return 0, httpx.Invalid("请填写新的 Cloudflare API Token 或 Zone ID；留空会保留每个节点原来的值")
	}
	ids, err = normalizeExternalIDs(ids)
	if err != nil {
		return 0, err
	}
	query, args := bulkUpdateQuery(strings.Join(sets, ", "), ids, values...)
	return s.runBulkTx(ctx, ids, func(tx *sql.Tx) (int64, error) {
		res, err := tx.ExecContext(ctx, query, args...)
		if err != nil {
			return 0, err
		}
		return res.RowsAffected()
	})
}
