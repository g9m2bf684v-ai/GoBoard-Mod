package v2node

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"

	"goboard/internal/service"
	"goboard/internal/store/db"
)

// ErrBadData means a node payload was structurally invalid. The handler
// returns 400; it is not an authentication failure.
var ErrBadData = errors.New("v2node: invalid data")

// ParseTraffic parses UniProxy/push's map form:
//
//	{"12":[upload,download],"13":[upload,download]}
//
// Empty bodies are accepted as no traffic. Negative values are clamped to
// zero, matching the gvboard v2node behaviour.
func ParseTraffic(body []byte) (map[int64][2]int64, error) {
	out := map[int64][2]int64{}
	if len(bytes.TrimSpace(body)) == 0 {
		return out, nil
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	var raw any
	if err := dec.Decode(&raw); err != nil {
		return nil, ErrBadData
	}
	m, ok := raw.(map[string]any)
	if !ok {
		return nil, ErrBadData
	}
	for key, value := range m {
		id, err := strconv.ParseInt(key, 10, 64)
		if err != nil || id <= 0 {
			continue
		}
		pair, ok := value.([]any)
		if !ok || len(pair) < 2 {
			continue
		}
		out[id] = [2]int64{trafficNumber(pair[0]), trafficNumber(pair[1])}
	}
	return out, nil
}

func trafficNumber(v any) int64 {
	var n int64
	switch x := v.(type) {
	case json.Number:
		if i, err := x.Int64(); err == nil {
			n = i
		} else if f, err := x.Float64(); err == nil {
			n = int64(f)
		}
	case string:
		n, _ = strconv.ParseInt(strings.TrimSpace(x), 10, 64)
	}
	if n < 0 {
		return 0
	}
	return n
}

// ParseAlive parses UniProxy/alive's map form:
//
//	{"12":["1.2.3.4_7","5.6.7.8_7"]}
func ParseAlive(body []byte) (map[int64][]string, error) {
	out := map[int64][]string{}
	if len(bytes.TrimSpace(body)) == 0 {
		return out, nil
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	var raw any
	if err := dec.Decode(&raw); err != nil {
		return nil, ErrBadData
	}
	m, ok := raw.(map[string]any)
	if !ok {
		return nil, ErrBadData
	}
	for key, value := range m {
		id, err := strconv.ParseInt(key, 10, 64)
		if err != nil || id <= 0 {
			continue
		}
		list, ok := value.([]any)
		if !ok {
			continue
		}
		ips := make([]string, 0, len(list))
		for _, item := range list {
			switch x := item.(type) {
			case string:
				ips = append(ips, x)
			case json.Number:
				ips = append(ips, x.String())
			}
		}
		out[id] = ips
	}
	return out, nil
}

// Push records traffic reported by a v2node node through GoBoard's existing
// traffic service. That service enforces group membership and rate limits and
// owns the queue/idempotency policy, so v2node nodes and soga nodes account
// traffic through the same path.
func (s *Service) Push(ctx context.Context, server *db.Server, data map[int64][2]int64) error {
	if len(data) == 0 {
		return nil
	}
	items := make([]service.Traffic, 0, len(data))
	for id, pair := range data {
		items = append(items, service.Traffic{ID: id, Upload: pair[0], Download: pair[1]})
	}
	if err := s.nodes.AddTraffic(ctx, server, items); err != nil {
		return err
	}
	if s.tracker != nil {
		s.tracker.Pushed(server.ID)
	}
	return nil
}

// Alive records online IPs through GoBoard's online tracker.
func (s *Service) Alive(ctx context.Context, server *db.Server, data map[int64][]string) error {
	items := make([]service.AliveIP, 0, len(data))
	for id, raw := range data {
		ips := parseAliveIPs(raw)
		if len(ips) == 0 {
			continue
		}
		items = append(items, service.AliveIP{ID: id, IPs: ips})
	}
	// 空报告也要覆盖该节点的在线状态，与 soga 的 alive_ip 行为一致；否则节点上
	// 所有用户断开后，面板要等 TTL 才能把旧 IP 清掉。
	return s.nodes.SetAlive(ctx, server, items)
}

// envUsers is used by the handler to distinguish user-list JSON from other
// endpoint responses. It also documents the exact envelope v2node expects.
func envUsers(users []User) UsersEnvelope {
	if users == nil {
		users = []User{}
	}
	return UsersEnvelope{Users: users}
}
