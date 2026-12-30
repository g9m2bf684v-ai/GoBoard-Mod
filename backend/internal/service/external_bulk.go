package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	"goboard/internal/httpx"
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
	proxyURL, err = normalizeProxyAddress(proxyURL)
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
	}
	s.invalidateSnapshot()
	return count, nil
}
