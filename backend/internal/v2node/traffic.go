package v2node

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"goboard/internal/service"
	"goboard/internal/store/db"
)

// ErrBadData means a node payload was structurally invalid. The handler
// returns 400; it is not an authentication failure.
var ErrBadData = errors.New("v2node: invalid data")

// maxReportEntries matches the soga node report limit. The body is already
// capped by http.MaxBytesReader, but an explicit item cap keeps a compact
// payload from exhausting the decoder/map budget. The per-user alive IP list
// has the much smaller limit maxAliveIPsPerUser (256).
const maxReportEntries = 200_000

// ParseTraffic parses the v2node UniProxy/push map form:
//
//	{"12":[upload,download],"13":[0,4096]}
//
// It is a streaming decoder: entries are consumed one at a time instead of
// decoding the whole body into an unbounded map[string]any. Invalid user IDs
// and non-array values are skipped like the source panel; valid entries with
// negative, fractional, non-numeric or out-of-range traffic are rejected so a
// node cannot silently under-report or overflow a BIGINT.
func ParseTraffic(body []byte) (map[int64][2]int64, error) {
	return ParseTrafficReader(bytes.NewReader(body))
}

// ParseTrafficReader is the streaming entry point used by the HTTP handler.
func ParseTrafficReader(r io.Reader) (map[int64][2]int64, error) {
	dec := json.NewDecoder(r)
	dec.UseNumber()
	out := map[int64][2]int64{}
	tok, err := dec.Token()
	if errors.Is(err, io.EOF) {
		return out, nil
	}
	if err != nil {
		return nil, reportDecodeError(err)
	}
	if delim, ok := tok.(json.Delim); !ok || delim != '{' {
		return nil, ErrBadData
	}
	entries := 0
	for dec.More() {
		keyToken, err := dec.Token()
		if err != nil {
			return nil, reportDecodeError(err)
		}
		key, ok := keyToken.(string)
		if !ok {
			return nil, ErrBadData
		}
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return nil, reportDecodeError(err)
		}
		entries++
		if entries > maxReportEntries {
			return nil, ErrBadData
		}
		id, err := strconv.ParseInt(key, 10, 64)
		if err != nil || id <= 0 {
			continue
		}
		upload, download, ok, err := parseTrafficPair(raw)
		if err != nil {
			return nil, err
		}
		if ok {
			out[id] = [2]int64{upload, download}
		}
	}
	if _, err := dec.Token(); err != nil {
		return nil, reportDecodeError(err)
	}
	if err := ensureEOF(dec); err != nil {
		return nil, err
	}
	return out, nil
}

// reportDecodeError keeps http.MaxBytesError intact so the handler can answer
// 413, while collapsing JSON syntax/type errors to the stable 400 contract.
func reportDecodeError(err error) error {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return err
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return ErrBadData
	}
	return ErrBadData
}

func ensureEOF(dec *json.Decoder) error {
	if _, err := dec.Token(); errors.Is(err, io.EOF) {
		return nil
	} else if err != nil {
		return reportDecodeError(err)
	}
	return ErrBadData
}

// parseTrafficPair validates the first two numbers of a pair. It returns
// ok=false for non-array or too-short values, matching the source panel's
// tolerant parsing; malformed numeric values are errors.
func parseTrafficPair(raw json.RawMessage) (upload, download int64, ok bool, err error) {
	var items []json.RawMessage
	if err := json.Unmarshal(raw, &items); err != nil {
		return 0, 0, false, nil
	}
	if len(items) < 2 {
		return 0, 0, false, nil
	}
	if upload, err = parseTrafficNumber(items[0]); err != nil {
		return 0, 0, false, ErrBadData
	}
	if download, err = parseTrafficNumber(items[1]); err != nil {
		return 0, 0, false, ErrBadData
	}
	return upload, download, true, nil
}

func parseTrafficNumber(raw json.RawMessage) (int64, error) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return 0, ErrBadData
	}
	if raw[0] == '"' {
		var text string
		if err := json.Unmarshal(raw, &text); err != nil {
			return 0, ErrBadData
		}
		n, err := strconv.ParseInt(strings.TrimSpace(text), 10, 64)
		if err != nil || n < 0 {
			return 0, ErrBadData
		}
		return n, nil
	}
	if raw[0] != '-' && (raw[0] < '0' || raw[0] > '9') {
		return 0, ErrBadData
	}
	var num json.Number
	if err := json.Unmarshal(raw, &num); err != nil {
		return 0, ErrBadData
	}
	n, err := num.Int64()
	if err != nil || n < 0 {
		return 0, ErrBadData
	}
	return n, nil
}

// ParseAlive parses v2node UniProxy/alive's map form:
//
//	{"12":["1.2.3.4_7","5.6.7.8_7"]}
func ParseAlive(body []byte) (map[int64][]string, error) {
	return ParseAliveReader(bytes.NewReader(body))
}

// ParseAliveReader streams the alive report. Each per-user list is capped at
// maxAliveIPsPerUser (256) without rejecting the rest of the report, and a
// non-array value is ignored like the source panel.
func ParseAliveReader(r io.Reader) (map[int64][]string, error) {
	dec := json.NewDecoder(r)
	dec.UseNumber()
	out := map[int64][]string{}
	tok, err := dec.Token()
	if errors.Is(err, io.EOF) {
		return out, nil
	}
	if err != nil {
		return nil, reportDecodeError(err)
	}
	if delim, ok := tok.(json.Delim); !ok || delim != '{' {
		return nil, ErrBadData
	}
	entries := 0
	for dec.More() {
		keyToken, err := dec.Token()
		if err != nil {
			return nil, reportDecodeError(err)
		}
		key, ok := keyToken.(string)
		if !ok {
			return nil, ErrBadData
		}
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return nil, reportDecodeError(err)
		}
		entries++
		if entries > maxReportEntries {
			return nil, ErrBadData
		}
		id, err := strconv.ParseInt(key, 10, 64)
		if err != nil || id <= 0 {
			continue
		}
		var items []json.RawMessage
		if err := json.Unmarshal(raw, &items); err != nil {
			continue
		}
		ips := make([]string, 0, min(len(items), maxAliveIPsPerUser))
		for _, item := range items {
			if len(ips) >= maxAliveIPsPerUser {
				break
			}
			item = bytes.TrimSpace(item)
			if len(item) == 0 {
				continue
			}
			if item[0] == '"' {
				var text string
				if err := json.Unmarshal(item, &text); err == nil {
					ips = append(ips, text)
				}
				continue
			}
			if item[0] == '-' || (item[0] >= '0' && item[0] <= '9') {
				var num json.Number
				if err := json.Unmarshal(item, &num); err == nil {
					ips = append(ips, num.String())
				}
			}
		}
		out[id] = ips
	}
	if _, err := dec.Token(); err != nil {
		return nil, reportDecodeError(err)
	}
	if err := ensureEOF(dec); err != nil {
		return nil, err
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
