package service

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

// V3BoardEnv 是从旧 V3Board .env 中推导出的迁移/兼容参数。
type V3BoardEnv struct {
	RedisAddr             string
	RedisPassword         string
	LegacySessionDB       int
	LegacySessionPrefixes []string
	AppName               string
	// RedisPasswordSet 表示 .env 中 REDIS_PASSWORD 非空；CompatYAML 不打印密码本身。
	RedisPasswordSet bool
}

// ReadV3BoardEnv 解析 V3Board 的 .env，并推导 Laravel cache 的 Redis DB/前缀。
//
// V3Board 的登录会话保存在 cache 使用的 Redis DB（REDIS_CACHE_DB，默认 1），
// key 由 connection prefix + cache prefix + ":" + "USER_SESSIONS_" + userID 组成。
// 前缀优先取 REDIS_PREFIX/CACHE_PREFIX；未设置时按 Laravel 默认规则由 APP_NAME
// 生成。该函数只读取文件，不连接 Redis。
func ReadV3BoardEnv(path string) (*V3BoardEnv, error) {
	values, err := godotenv.Read(path)
	if err != nil {
		return nil, fmt.Errorf("读取 V3Board .env 失败：%w", err)
	}
	get := func(key string) string {
		value := strings.TrimSpace(values[key])
		if strings.EqualFold(value, "null") || strings.EqualFold(value, "none") {
			return ""
		}
		return value
	}
	appName := get("APP_NAME")
	if appName == "" {
		appName = "V2Board"
	}
	slug := laravelSlug(appName)
	redisPrefix := get("REDIS_PREFIX")
	if redisPrefix == "" {
		redisPrefix = slug + "_database_"
	}
	cachePrefix := get("CACHE_PREFIX")
	if cachePrefix == "" {
		cachePrefix = slug + "_cache"
	}
	db := 1
	if raw := get("REDIS_CACHE_DB"); raw != "" {
		db, err = strconv.Atoi(raw)
		if err != nil || db < 0 {
			return nil, fmt.Errorf("V3Board .env 中 REDIS_CACHE_DB 不是有效的 Redis DB 编号")
		}
	}
	host, port := get("REDIS_HOST"), get("REDIS_PORT")
	if host == "" {
		host = "127.0.0.1"
	}
	if port == "" {
		port = "6379"
	}
	password := get("REDIS_PASSWORD")
	if strings.EqualFold(password, "null") || strings.EqualFold(password, "none") {
		password = ""
	}
	return &V3BoardEnv{
		RedisAddr: net.JoinHostPort(host, port), RedisPassword: password,
		LegacySessionDB: db, LegacySessionPrefixes: []string{redisPrefix + cachePrefix + ":"},
		AppName: appName, RedisPasswordSet: password != "",
	}, nil
}

// laravelSlug 近似 Laravel Str::slug 对 ASCII APP_NAME 的默认处理。
func laravelSlug(s string) string {
	var b strings.Builder
	sep := false
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			sep = false
			continue
		}
		if !sep {
			b.WriteByte('_')
			sep = true
		}
	}
	out := strings.Trim(b.String(), "_")
	if out == "" {
		return "laravel"
	}
	return out
}

// CompatYAML 返回可直接粘贴到 GoBoard config.yaml 的 compat/redis 段。
// 密码留空，避免把 REDIS_PASSWORD 写进终端日志；如 .env 有密码，调用方应提示
// 管理员自行填写或通过 GOBOARD_REDIS_PASSWORD 注入。
func (e *V3BoardEnv) CompatYAML() string {
	var b strings.Builder
	b.WriteString("compat:\n")
	b.WriteString("  v2board_api: true\n")
	b.WriteString("  legacy_subscribe: true\n")
	b.WriteString("  legacy_callback: true\n")
	b.WriteString("  v3board_migration: true\n")
	b.WriteString("  legacy_sessions: true\n")
	fmt.Fprintf(&b, "  legacy_session_db: %d\n", e.LegacySessionDB)
	prefix := ""
	if len(e.LegacySessionPrefixes) > 0 {
		prefix = e.LegacySessionPrefixes[0]
	}
	fmt.Fprintf(&b, "  legacy_session_prefixes: [%s]\n", strconv.Quote(prefix))
	b.WriteString("\nredis:\n")
	fmt.Fprintf(&b, "  addr: %s\n", strconv.Quote(e.RedisAddr))
	if e.RedisPasswordSet {
		b.WriteString("  password: \"\"  # điền REDIS_PASSWORD từ .env (không in ra để tránh lộ)\n")
	} else {
		b.WriteString("  password: \"\"\n")
	}
	return b.String()
}

// LoadLegacySettingsJSON 读取旧迁移包导出的 config/settings.json（或等价的
// config/v2board.php 缓存配置），转换成 Importer 使用的旧设置 map。
// 只转换标量/数组，供 import_settings.go 的既有字段映射使用；不打印任何密钥。
func LoadLegacySettingsJSON(path string) (map[string]string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("读取 V3Board settings JSON 失败：%w", err)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var root map[string]any
	if err := dec.Decode(&root); err != nil {
		return nil, fmt.Errorf("V3Board settings JSON 格式不正确：%w", err)
	}
	if nested, ok := root["v2board"].(map[string]any); ok {
		root = nested
	}
	out := make(map[string]string, len(root))
	for key, value := range root {
		text, ok, err := legacySettingText(value)
		if err != nil {
			return nil, fmt.Errorf("V3Board settings.%s 无法转换：%w", key, err)
		}
		if ok {
			out[key] = text
		}
	}
	if out == nil {
		out = map[string]string{}
	}
	return out, nil
}

func legacySettingText(v any) (string, bool, error) {
	switch x := v.(type) {
	case nil:
		return "", false, nil
	case string:
		return x, true, nil
	case json.Number:
		return x.String(), true, nil
	case bool:
		return strconv.FormatBool(x), true, nil
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64), true, nil
	case []any, map[string]any:
		raw, err := json.Marshal(x)
		return string(raw), true, err
	default:
		return fmt.Sprint(x), true, nil
	}
}
