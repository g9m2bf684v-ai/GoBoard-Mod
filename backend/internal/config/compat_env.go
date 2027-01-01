package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

// compatEnvKeys 是 compat 段支持的环境变量。环境变量优先于 config.yaml，
// 方便直接放在 /etc/goboard/goboard.env 中切换，不必另建 YAML 文件。
var compatEnvKeys = []string{
	"GOBOARD_COMPAT_V2BOARD_API",
	"GOBOARD_COMPAT_LEGACY_SUBSCRIBE",
	"GOBOARD_COMPAT_LEGACY_CALLBACK",
	"GOBOARD_COMPAT_V3BOARD_MIGRATION",
	"GOBOARD_COMPAT_LEGACY_SESSIONS",
	"GOBOARD_COMPAT_LEGACY_SESSION_DB",
	"GOBOARD_COMPAT_LEGACY_SESSION_PREFIXES",
}

// applyCompatEnv 用环境变量覆盖配置文件和默认值。布尔/整数的空值视为未设置；
// 前缀设为空值表示清空列表（用于关闭 Redis fallback）。
func (c *Config) applyCompatEnv() error {
	boolEnv := func(key string, dst *bool) error {
		value, ok := os.LookupEnv(key)
		if !ok || strings.TrimSpace(value) == "" {
			return nil
		}
		parsed, err := strconv.ParseBool(strings.TrimSpace(value))
		if err != nil {
			return fmt.Errorf("%s 应为 true 或 false", key)
		}
		*dst = parsed
		return nil
	}
	for _, field := range []struct {
		key string
		dst *bool
	}{
		{"GOBOARD_COMPAT_V2BOARD_API", &c.Compat.V2BoardAPI},
		{"GOBOARD_COMPAT_LEGACY_SUBSCRIBE", &c.Compat.LegacySubscribe},
		{"GOBOARD_COMPAT_LEGACY_CALLBACK", &c.Compat.LegacyCallback},
		{"GOBOARD_COMPAT_V3BOARD_MIGRATION", &c.Compat.V3boardMigration},
		{"GOBOARD_COMPAT_LEGACY_SESSIONS", &c.Compat.LegacySessions},
	} {
		if err := boolEnv(field.key, field.dst); err != nil {
			return err
		}
	}
	if value, ok := os.LookupEnv("GOBOARD_COMPAT_LEGACY_SESSION_DB"); ok && strings.TrimSpace(value) != "" {
		n, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil {
			return fmt.Errorf("GOBOARD_COMPAT_LEGACY_SESSION_DB 应为整数")
		}
		c.Compat.LegacySessionDB = n
	}
	if value, ok := os.LookupEnv("GOBOARD_COMPAT_LEGACY_SESSION_PREFIXES"); ok {
		value = strings.TrimSpace(value)
		if value == "" {
			c.Compat.LegacySessionPrefixes = nil
		} else {
			prefixes := make([]string, 0, strings.Count(value, ",")+1)
			for _, part := range strings.Split(value, ",") {
				if prefix := strings.TrimSpace(part); prefix != "" {
					prefixes = append(prefixes, prefix)
				}
			}
			c.Compat.LegacySessionPrefixes = prefixes
		}
	}
	return nil
}
