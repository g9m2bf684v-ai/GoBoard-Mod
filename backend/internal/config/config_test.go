package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseDSNForcesUTF8MB4AndParseTime(t *testing.T) {
	cfg, err := ParseDSN("user:pass@tcp(127.0.0.1:3306)/goboard?charset=utf8mb3&collation=utf8mb3_general_ci")
	if err != nil {
		t.Fatal(err)
	}
	dsn := cfg.FormatDSN()
	for _, want := range []string{"charset=utf8mb4", "collation=utf8mb4_general_ci", "parseTime=true"} {
		if !strings.Contains(dsn, want) {
			t.Errorf("DSN %q does not contain %q", dsn, want)
		}
	}
	if strings.Contains(dsn, "utf8mb3") {
		t.Errorf("DSN kept an unsafe charset: %q", dsn)
	}
}

// writeTestConfig 写入一份 config.yaml 并设置 Load 所需的基础环境变量。
// 测试不读取宿主机 /etc/goboard/config.yaml，GOBOARD_CONFIG 始终指向临时文件。
func writeTestConfig(t *testing.T, content string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if content != "" {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("GOBOARD_CONFIG", path)
	t.Setenv("GOBOARD_JWT_SECRET", strings.Repeat("s", 32))
	t.Setenv("GOBOARD_DSN", "user:pass@tcp(127.0.0.1:3306)/goboard")
	t.Setenv("GOBOARD_REDIS_ADDR", "127.0.0.1:6379")
	t.Setenv("GOBOARD_REDIS_PASSWORD", "")
}

func unsetEnv(t *testing.T, key string) {
	t.Helper()
	old, ok := os.LookupEnv(key)
	if err := os.Unsetenv(key); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if ok {
			_ = os.Setenv(key, old)
		} else {
			_ = os.Unsetenv(key)
		}
	})
}

// clearCompatEnv 让测试不继承宿主机的 compat 环境变量。
func clearCompatEnv(t *testing.T) {
	t.Helper()
	for _, key := range compatEnvKeys {
		unsetEnv(t, key)
	}
}

// loadTestConfig 在不继承宿主机 compat 环境变量的情况下加载测试配置。
func loadTestConfig(t *testing.T, content string) (*Config, error) {
	t.Helper()
	writeTestConfig(t, content)
	clearCompatEnv(t)
	return Load()
}

func TestLoadCompatAllFields(t *testing.T) {
	cfg, err := loadTestConfig(t, `
compat:
  v2board_api: true
  legacy_subscribe: true
  legacy_callback: true
  v3board_migration: true
  legacy_sessions: true
  legacy_session_db: 3
  legacy_session_prefixes: ["v2board_database_v2board_cache:", "other_cache:"]
`)
	if err != nil {
		t.Fatal(err)
	}
	want := CompatConfig{
		V2BoardAPI: true, LegacySubscribe: true, LegacyCallback: true, V3boardMigration: true,
		LegacySessions: true, LegacySessionDB: 3,
		LegacySessionPrefixes: []string{"v2board_database_v2board_cache:", "other_cache:"},
	}
	if got := cfg.Compat; got.V2BoardAPI != want.V2BoardAPI || got.LegacySubscribe != want.LegacySubscribe ||
		got.LegacyCallback != want.LegacyCallback || got.V3boardMigration != want.V3boardMigration ||
		got.LegacySessions != want.LegacySessions || got.LegacySessionDB != want.LegacySessionDB ||
		strings.Join(got.LegacySessionPrefixes, ",") != strings.Join(want.LegacySessionPrefixes, ",") {
		t.Fatalf("compat = %+v, want %+v", got, want)
	}
}

func TestLoadCompatDefaultsWithoutBlock(t *testing.T) {
	cfg, err := loadTestConfig(t, "redis:\n  addr: \"127.0.0.1:6380\"\n")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Compat.V2BoardAPI || cfg.Compat.LegacySubscribe || cfg.Compat.LegacyCallback ||
		cfg.Compat.V3boardMigration || cfg.Compat.LegacySessions {
		t.Fatalf("compat flags must default to false: %+v", cfg.Compat)
	}
	if cfg.Compat.LegacySessionDB != 1 || len(cfg.Compat.LegacySessionPrefixes) != 0 {
		t.Fatalf("legacy session defaults = %+v", cfg.Compat)
	}
	if cfg.Redis.Addr != "127.0.0.1:6379" {
		t.Fatalf("redis.addr = %q, environment variable must win", cfg.Redis.Addr)
	}
}

func TestLoadCompatRedisFromFileWhenEnvUnset(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("redis:\n  addr: \"10.0.0.2:6379\"\n  password: \"secret\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GOBOARD_CONFIG", path)
	t.Setenv("GOBOARD_JWT_SECRET", strings.Repeat("s", 32))
	t.Setenv("GOBOARD_DSN", "user:pass@tcp(127.0.0.1:3306)/goboard")
	// 清掉环境变量，验证文件值生效。t.Setenv 负责在测试结束后恢复原值。
	t.Setenv("GOBOARD_REDIS_ADDR", "")
	t.Setenv("GOBOARD_REDIS_PASSWORD", "")
	if err := os.Unsetenv("GOBOARD_REDIS_ADDR"); err != nil {
		t.Fatal(err)
	}
	if err := os.Unsetenv("GOBOARD_REDIS_PASSWORD"); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Redis.Addr != "10.0.0.2:6379" || cfg.Redis.Password != "secret" {
		t.Fatalf("redis = %+v, want values from config.yaml", cfg.Redis)
	}
}

func TestLoadCompatAllowsLegacySessionsWithoutRedisPrefix(t *testing.T) {
	cfg, err := loadTestConfig(t, "compat:\n  legacy_sessions: true\n")
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Compat.LegacySessions || len(cfg.Compat.LegacySessionPrefixes) != 0 {
		t.Fatalf("legacy sessions config = %+v", cfg.Compat)
	}
}

func TestLoadCompatEnvOverridesFile(t *testing.T) {
	writeTestConfig(t, `
compat:
  v2board_api: false
  legacy_subscribe: false
  legacy_callback: false
  v3board_migration: false
  legacy_sessions: false
  legacy_session_db: 1
  legacy_session_prefixes: ["file:"]
`)
	clearCompatEnv(t)
	t.Setenv("GOBOARD_COMPAT_V2BOARD_API", "true")
	t.Setenv("GOBOARD_COMPAT_LEGACY_SUBSCRIBE", "true")
	t.Setenv("GOBOARD_COMPAT_LEGACY_CALLBACK", "true")
	t.Setenv("GOBOARD_COMPAT_V3BOARD_MIGRATION", "true")
	t.Setenv("GOBOARD_COMPAT_LEGACY_SESSIONS", "true")
	t.Setenv("GOBOARD_COMPAT_LEGACY_SESSION_DB", "4")
	t.Setenv("GOBOARD_COMPAT_LEGACY_SESSION_PREFIXES", " first:, second: , ,")

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Compat.V2BoardAPI || !cfg.Compat.LegacySubscribe || !cfg.Compat.LegacyCallback ||
		!cfg.Compat.V3boardMigration || !cfg.Compat.LegacySessions || cfg.Compat.LegacySessionDB != 4 {
		t.Fatalf("compat env did not override file: %+v", cfg.Compat)
	}
	if got := strings.Join(cfg.Compat.LegacySessionPrefixes, ","); got != "first:,second:" {
		t.Fatalf("prefixes = %q", got)
	}
}

func TestLoadCompatEnvDisablesSessionsAndClearsPrefixes(t *testing.T) {
	writeTestConfig(t, "compat:\n  legacy_sessions: true\n  legacy_session_prefixes: [\"file:\"]\n")
	clearCompatEnv(t)
	t.Setenv("GOBOARD_COMPAT_LEGACY_SESSIONS", "false")
	t.Setenv("GOBOARD_COMPAT_LEGACY_SESSION_PREFIXES", "")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Compat.LegacySessions || len(cfg.Compat.LegacySessionPrefixes) != 0 {
		t.Fatalf("env should disable sessions and clear prefixes: %+v", cfg.Compat)
	}
}

func TestLoadCompatEnvRejectsInvalidValues(t *testing.T) {
	for _, tc := range []struct{ name, key, value string }{
		{"bool", "GOBOARD_COMPAT_V2BOARD_API", "maybe"},
		{"db", "GOBOARD_COMPAT_LEGACY_SESSION_DB", "abc"},
		{"negative-db", "GOBOARD_COMPAT_LEGACY_SESSION_DB", "-1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			writeTestConfig(t, "")
			clearCompatEnv(t)
			t.Setenv(tc.key, tc.value)
			if _, err := Load(); err == nil {
				t.Fatalf("%s=%q should be rejected", tc.key, tc.value)
			}
		})
	}
}

func TestLoadCompatEnvWithoutConfigFile(t *testing.T) {
	if _, err := os.Stat(configFile); err == nil {
		t.Skip("default compat config file exists on this machine")
	}
	writeTestConfig(t, "")
	t.Setenv("GOBOARD_CONFIG", "")
	clearCompatEnv(t)
	t.Setenv("GOBOARD_COMPAT_V2BOARD_API", "true")
	t.Setenv("GOBOARD_COMPAT_LEGACY_SUBSCRIBE", "true")
	t.Setenv("GOBOARD_COMPAT_LEGACY_SESSIONS", "true")
	t.Setenv("GOBOARD_COMPAT_LEGACY_SESSION_PREFIXES", "")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Compat.V2BoardAPI || !cfg.Compat.LegacySubscribe || !cfg.Compat.LegacySessions {
		t.Fatalf("env should work without config file: %+v", cfg.Compat)
	}
	if len(cfg.Compat.LegacySessionPrefixes) != 0 {
		t.Fatalf("prefixes should be empty: %+v", cfg.Compat)
	}
}

func TestLoadUploadDir(t *testing.T) {
	t.Run("web dir parent", func(t *testing.T) {
		writeTestConfig(t, "{}")
		clearCompatEnv(t)
		t.Setenv("GOBOARD_WEB_DIR", "/srv/goboard/web")
		t.Setenv("GOBOARD_UPLOAD_DIR", "")
		cfg, err := Load()
		if err != nil {
			t.Fatal(err)
		}
		if cfg.UploadDir != "/srv/goboard/data/uploads" {
			t.Fatalf("upload dir = %q", cfg.UploadDir)
		}
	})
	t.Run("executable fallback", func(t *testing.T) {
		writeTestConfig(t, "{}")
		clearCompatEnv(t)
		t.Setenv("GOBOARD_WEB_DIR", "")
		t.Setenv("GOBOARD_UPLOAD_DIR", "")
		cfg, err := Load()
		if err != nil {
			t.Fatal(err)
		}
		exe, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		if resolved, err := filepath.EvalSymlinks(exe); err == nil {
			exe = resolved
		}
		if want := filepath.Join(filepath.Dir(exe), "data", "uploads"); cfg.UploadDir != want {
			t.Fatalf("upload dir = %q, want %q", cfg.UploadDir, want)
		}
	})
	t.Run("explicit env", func(t *testing.T) {
		writeTestConfig(t, "{}")
		clearCompatEnv(t)
		t.Setenv("GOBOARD_UPLOAD_DIR", "/var/lib/goboard/uploads")
		cfg, err := Load()
		if err != nil {
			t.Fatal(err)
		}
		if cfg.UploadDir != "/var/lib/goboard/uploads" {
			t.Fatalf("upload dir = %q", cfg.UploadDir)
		}
	})
}

func TestDefaultUploadDir(t *testing.T) {
	for _, test := range []struct {
		name       string
		webDir     string
		executable string
		want       string
	}{
		{"absolute web dir", "/srv/goboard/web", "/opt/goboard/goboard", "/srv/goboard/data/uploads"},
		{"executable dir", "", "/usr/local/goboard/goboard", "/usr/local/goboard/data/uploads"},
		{"relative web dir", "web", "/opt/goboard/goboard", "/opt/goboard/data/uploads"},
		{"no stable path", "", "", "data/uploads"},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := defaultUploadDir(test.webDir, test.executable); got != test.want {
				t.Fatalf("got %q, want %q", got, test.want)
			}
		})
	}
}
