package compat

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/redis/go-redis/v9"

	"goboard/internal/config"
)

// ExportedSession is one USER_SESSIONS_<id> string and its remaining TTL. The
// raw PHP serialize payload is kept verbatim so the importer can preserve every
// GUID without relying on this package's metadata parser.
type ExportedSession struct {
	Key             string `json:"key"`
	UserID          int64  `json:"user_id"`
	RawPHPSerialize string `json:"raw_php_serialize"`
	TTLms           int64  `json:"ttl_ms"`
}

type sessionExporter interface {
	Scan(ctx context.Context, cursor uint64, match string, count int64) *redis.ScanCmd
	Get(ctx context.Context, key string) *redis.StringCmd
	PTTL(ctx context.Context, key string) *redis.DurationCmd
}

// ExportSessions connects to Redis read-only, scans each configured prefix with
// SCAN (never KEYS), and returns every key with its raw value and PTTL. Expired
// keys (-2 ms) are dropped. -1 ms means no expiry and is preserved.
func ExportSessions(ctx context.Context, opts config.RedisConfig, db int, prefixes []string) ([]ExportedSession, error) {
	store, err := NewStore(ctx, opts, db, prefixes)
	if err != nil {
		return nil, err
	}
	defer store.Close()
	return store.ExportSessions(ctx)
}

// ExportSessions snapshots the keys belonging to the store's configured
// prefixes. A key that expires between SCAN and GET is simply skipped.
func (s *Store) ExportSessions(ctx context.Context) ([]ExportedSession, error) {
	if s == nil || s.getter == nil {
		return nil, errors.New("旧会话 Redis 尚未初始化")
	}
	exporter, ok := s.getter.(sessionExporter)
	if !ok {
		return nil, errors.New("当前 Redis 客户端不支持扫描会话键")
	}
	seen := map[string]bool{}
	var out []ExportedSession
	for _, prefix := range s.prefixes {
		var cursor uint64
		for {
			keys, next, err := exporter.Scan(ctx, cursor, prefix+"USER_SESSIONS_*", 1000).Result()
			if err != nil {
				return nil, err
			}
			for _, key := range keys {
				if seen[key] {
					continue
				}
				seen[key] = true
				userID, ok := sessionKeyUserID(prefix, key)
				if !ok {
					continue
				}
				raw, err := exporter.Get(ctx, key).Bytes()
				if errors.Is(err, redis.Nil) {
					continue
				}
				if err != nil {
					return nil, err
				}
				pttl, err := exporter.PTTL(ctx, key).Result()
				if errors.Is(err, redis.Nil) {
					continue
				}
				if err != nil {
					return nil, err
				}
				ttl := int64(-1)
				if pttl == 0 {
					ttl = 0
				} else if pttl > 0 {
					ttl = pttl.Milliseconds()
				} else if pttl < 0 {
					// go-redis represents Redis -1 and -2 as -1ns and -2ns.
					ttl = int64(pttl)
					if ttl != -1 && ttl != -2 {
						ttl = -1
					}
				}
				if ttl == -2 {
					continue
				}
				out = append(out, ExportedSession{
					Key: key, UserID: userID, RawPHPSerialize: string(raw), TTLms: ttl,
				})
			}
			cursor = next
			if cursor == 0 {
				break
			}
		}
	}
	slices.SortFunc(out, func(a, b ExportedSession) int { return strings.Compare(a.Key, b.Key) })
	return out, nil
}

func sessionKeyUserID(prefix, key string) (int64, bool) {
	base := prefix + "USER_SESSIONS_"
	if !strings.HasPrefix(key, base) {
		return 0, false
	}
	id, err := strconv.ParseInt(strings.TrimPrefix(key, base), 10, 64)
	if err != nil || id <= 0 {
		return 0, false
	}
	return id, true
}

// ValidateSessionPrefix rejects empty input early with a useful error instead
// of silently scanning no keys.
func ValidateSessionPrefix(prefix string) error {
	if strings.TrimSpace(prefix) == "" {
		return fmt.Errorf("旧会话 Redis 前缀为空")
	}
	return nil
}
