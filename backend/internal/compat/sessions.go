// Package compat 读取 v3board 写入 Redis 的登录会话。
//
// 该包只做只读访问：除了连接时的 PING，不会向 Redis 写入、删除或修改任何键。
// 连接只在 compat.legacy_sessions 开启时建立；其余安装不依赖 Redis。
package compat

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"

	"goboard/internal/config"
)

// Session 是 v3board 中一条登录会话的元数据。
type Session struct {
	IP        string
	LoginAt   time.Time
	UserAgent string
}

// SessionStore 是旧会话来源。测试可以注入内存实现。
type SessionStore interface {
	// Lookup 返回指定用户、指定会话 ID 的元数据；不存在时 found=false。
	Lookup(ctx context.Context, userID int64, session string) (Session, bool, error)
	Close() error
}

// sessionGetter 抽取 Store 实际使用的 Redis 命令，便于单元测试不连接真实 Redis。
type sessionGetter interface {
	Get(ctx context.Context, key string) *redis.StringCmd
}

// Store 读取 v3board 的 USER_SESSIONS_<userID> 字符串。
//
// v3board（Laravel）把一个用户的全部会话存在一个字符串里：
//
//	<prefix>USER_SESSIONS_<userID>
//	value = PHP serialize(array guid => array('ip'=>..., 'login_at'=>..., 'ua'=>...))
//
// 前缀通常是 "<slug(APP_NAME)>_database_<slug(APP_NAME)>_cache:"，例如
// v2board_database_v2board_cache:。
type Store struct {
	getter   sessionGetter
	closer   func() error
	prefixes []string
}

// NewStore 连接 v3board 的 Redis 库并校验连通性。Redis 不可达时返回错误，
// 调用方应记警告并继续启动，不能因此中断 GoBoard 的原生登录。
func NewStore(ctx context.Context, opts config.RedisConfig, db int, prefixes []string) (*Store, error) {
	clean := cleanPrefixes(prefixes)
	if len(clean) == 0 {
		return nil, errors.New("未配置原项目会话键前缀")
	}
	client := redis.NewClient(&redis.Options{
		Addr:         opts.Addr,
		Password:     opts.Password,
		DB:           db,
		DialTimeout:  2 * time.Second,
		ReadTimeout:  time.Second,
		WriteTimeout: time.Second,
		PoolSize:     2,
	})
	pingCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if err := client.Ping(pingCtx).Err(); err != nil {
		_ = client.Close()
		// 错误中只有地址，不包含旧面板的会话或 JWT。
		return nil, fmt.Errorf("连接原项目会话 Redis（DB %d）失败：%w", db, err)
	}
	return &Store{getter: client, closer: client.Close, prefixes: clean}, nil
}

// OpenStore 根据 compat 配置决定是否连接 Redis。legacy_sessions 为 false 时不建立
// 任何连接，也不要求安装 Redis。
func OpenStore(ctx context.Context, compat config.CompatConfig, opts config.RedisConfig) (SessionStore, error) {
	if !compat.LegacySessions {
		return nil, nil
	}
	// Imported session rows are the primary credential store. Prefixes only
	// enable the optional Redis fallback for sessions not yet imported.
	if len(cleanPrefixes(compat.LegacySessionPrefixes)) == 0 {
		return nil, nil
	}
	return NewStore(ctx, opts, compat.LegacySessionDB, compat.LegacySessionPrefixes)
}

// newStoreForTest 允许测试注入 getter。
func newStoreForTest(getter sessionGetter, prefixes []string) *Store {
	return &Store{getter: getter, closer: func() error { return nil }, prefixes: cleanPrefixes(prefixes)}
}

func cleanPrefixes(prefixes []string) []string {
	out := make([]string, 0, len(prefixes))
	for _, p := range prefixes {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

type sessionScanner interface {
	Scan(ctx context.Context, cursor uint64, match string, count int64) *redis.ScanCmd
}

// CountSessions 只读统计配置前缀下 USER_SESSIONS_* 的 key 数量，供迁移工具检查
// legacy_session_prefixes/DB 是否指对。它使用 SCAN，不读取或修改 key 内容。
func (s *Store) CountSessions(ctx context.Context) (int, error) {
	if s == nil {
		return 0, nil
	}
	scanner, ok := s.getter.(sessionScanner)
	if !ok {
		return 0, errors.New("当前 Redis 客户端不支持扫描会话键")
	}
	total := 0
	for _, prefix := range s.prefixes {
		var cursor uint64
		for {
			keys, next, err := scanner.Scan(ctx, cursor, sessionBase(prefix)+"*", 1000).Result()
			if err != nil {
				return 0, err
			}
			total += len(keys)
			cursor = next
			if cursor == 0 {
				break
			}
		}
	}
	return total, nil
}

// Prefixes 返回配置的键前缀，供启动日志和诊断使用。
func (s *Store) Prefixes() []string {
	if s == nil {
		return nil
	}
	return append([]string(nil), s.prefixes...)
}

// Close 关闭 Redis 连接。
func (s *Store) Close() error {
	if s == nil || s.closer == nil {
		return nil
	}
	return s.closer()
}

// sessionBase 把配置前缀规范成 USER_SESSIONS_<id> 之前的部分。
// 允许配置完整的 "USER_SESSIONS_" 前缀（兼容某些 fork 的配置示例），
// 但不会把它重复拼成 USER_SESSIONS_USER_SESSIONS_。
func sessionBase(prefix string) string {
	if strings.HasSuffix(prefix, "USER_SESSIONS_") {
		return prefix
	}
	return prefix + "USER_SESSIONS_"
}

// legacyKey 生成某个用户的会话键。
func legacyKey(prefix string, userID int64) string {
	return sessionBase(prefix) + strconv.FormatInt(userID, 10)
}

// Lookup 按配置顺序读取会话键。Redis 报错时返回错误，由调用方记录后按未登录处理；
// 不会把 token、JWT 或会话 GUID 写入错误信息和日志。
func (s *Store) Lookup(ctx context.Context, userID int64, session string) (Session, bool, error) {
	if s == nil || s.getter == nil || userID <= 0 || session == "" {
		return Session{}, false, nil
	}
	for _, prefix := range s.prefixes {
		raw, err := s.getter.Get(ctx, legacyKey(prefix, userID)).Bytes()
		if errors.Is(err, redis.Nil) {
			continue
		}
		if err != nil {
			return Session{}, false, err
		}
		if meta, ok := parsePHPSessions(raw, session); ok {
			return meta, true, nil
		}
	}
	return Session{}, false, nil
}

// WarnLookup 保持日志字段最小化：只记录用户和错误，不记录会话凭据。
func WarnLookup(ctx context.Context, userID int64, err error) {
	slog.WarnContext(ctx, "读取旧版登录会话失败，按未登录处理", "user_id", userID, "err", err)
}
