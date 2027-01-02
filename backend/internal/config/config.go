// Package config 从环境变量读取启动配置。
package config

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/goccy/go-yaml"
	amqp "github.com/rabbitmq/amqp091-go"
)

// CompatConfig 是与 V2Board / V3Board 旧客户端和旧面板对接的兼容开关。
//
// 默认值全部关闭，缺省时现有安装的行为不变。可在 config.yaml 的 compat
// 段中开启，也可用 GOBOARD_COMPAT_* 环境变量覆盖（环境变量优先）；
// 仅当开启 legacy_sessions 且配置了 Redis 前缀时才连接读取原项目的 Redis。
type CompatConfig struct {
	// V2BoardAPI 挂载原 /api/v1/passport、/api/v1/guest、/api/v1/user 和
	// /api/v1/admin 兼容路由。用户与管理员仍分别经过 GoBoard 的 JWT/RBAC 校验。
	V2BoardAPI bool `yaml:"v2board_api"`
	// LegacySubscribe 保留 /api/v1/client/subscribe?token=... 旧订阅地址。
	LegacySubscribe bool `yaml:"legacy_subscribe"`
	// LegacyCallback 保留旧支付回调与 Telegram Webhook 地址。
	LegacyCallback bool `yaml:"legacy_callback"`
	// V3boardMigration 标记本站由 v3board 迁移而来：启动时不执行会释放旧设备的
	// 清理任务，保留 v2_user_devices 中迁移过来的在线/空闲状态。
	V3boardMigration bool `yaml:"v3board_migration"`
	// LegacySessions 允许使用 v3board 的 auth_data（JWT + 已导入的数据库会话，
	// 或 legacy_session_prefixes 指定的 Redis 会话）登录旧客户端。会话已导入
	// session 表时，前缀可以留空；前缀只用于 Redis 回退。
	LegacySessions bool `yaml:"legacy_sessions"`
	// LegacySessionDB 是 v3board Laravel 缓存使用的 Redis DB（REDIS_CACHE_DB）。
	LegacySessionDB int `yaml:"legacy_session_db"`
	// LegacySessionPrefixes 是 USER_SESSIONS_ 之前的键前缀，按顺序尝试。
	LegacySessionPrefixes []string `yaml:"legacy_session_prefixes"`
}

// RedisConfig 只用于读取 v3board 会话；GoBoard 本身不依赖 Redis。
type RedisConfig struct {
	Addr     string `yaml:"addr"`
	Password string `yaml:"password"`
}

type Config struct {
	Listen         string
	JWTSecret      []byte
	MySQL          *mysql.Config
	MaxDBConns     int
	TrustedProxies []string
	// AMQPURL 是 RabbitMQ 的地址，含密码，不能写入日志；为空时流量直接写入数据库
	AMQPURL string
	// BackupDir 是数据库备份的目录，为空时不能备份
	BackupDir string
	// MySQLDump 是 mysqldump 的路径或名称
	MySQLDump string
	// MySQLClient 是 mysql 客户端的路径或名称，用于恢复备份
	MySQLClient string
	// WebDir 是两端构建产物所在的目录，为空时页面由其他程序提供
	WebDir string
	// ThemeDir 是旧 Vue 主题目录；为空时使用 WebDir/themes
	ThemeDir string
	// UploadDir 是管理员上传文件（如站点图标）的目录。
	UploadDir string
	// Compat 是旧面板兼容开关。来自 config.yaml 的 compat 段。
	Compat CompatConfig
	// Redis 只用于 compat.legacy_sessions 读取 v3board 会话。
	Redis RedisConfig
}

func Load() (*Config, error) {
	c := &Config{
		Listen:      cmp.Or(os.Getenv("GOBOARD_LISTEN"), "127.0.0.1:8080"),
		JWTSecret:   []byte(os.Getenv("GOBOARD_JWT_SECRET")),
		BackupDir:   os.Getenv("GOBOARD_BACKUP_DIR"),
		MySQLDump:   cmp.Or(os.Getenv("GOBOARD_MYSQLDUMP"), "mysqldump"),
		MySQLClient: cmp.Or(os.Getenv("GOBOARD_MYSQL"), "mysql"),
		WebDir:      os.Getenv("GOBOARD_WEB_DIR"),
		ThemeDir:    os.Getenv("GOBOARD_THEME_DIR"),
		UploadDir:   os.Getenv("GOBOARD_UPLOAD_DIR"),
		AMQPURL:     os.Getenv("GOBOARD_AMQP_URL"),
		Compat:      CompatConfig{LegacySessionDB: 1},
		Redis: RedisConfig{
			Addr:     os.Getenv("GOBOARD_REDIS_ADDR"),
			Password: os.Getenv("GOBOARD_REDIS_PASSWORD"),
		},
	}
	// HS256 的密钥短于哈希输出长度（32 字节）时可被离线暴力破解
	if len(c.JWTSecret) < 32 {
		return nil, errors.New("GOBOARD_JWT_SECRET 至少需要 32 字节")
	}

	var err error
	if c.MySQL, err = ParseDSN(os.Getenv("GOBOARD_DSN")); err != nil {
		// Parse errors can echo the DSN, including the database password.
		return nil, errors.New("GOBOARD_DSN 不正确，格式为 user:password@tcp(host:3306)/database")
	}
	c.MaxDBConns, err = strconv.Atoi(cmp.Or(os.Getenv("GOBOARD_DB_MAX_CONNS"), "20"))
	if err != nil || c.MaxDBConns < 2 {
		return nil, errors.New("GOBOARD_DB_MAX_CONNS 应为不小于 2 的整数")
	}
	if c.AMQPURL != "" {
		// 解析错误中含有完整的地址，不能返回
		if _, err := amqp.ParseURI(c.AMQPURL); err != nil {
			return nil, errors.New("GOBOARD_AMQP_URL 不正确，格式为 amqp://用户名:密码@地址:5672/，特殊字符需要转义")
		}
	}
	for p := range strings.SplitSeq(cmp.Or(os.Getenv("GOBOARD_TRUSTED_PROXIES"), "127.0.0.1,::1"), ",") {
		c.TrustedProxies = append(c.TrustedProxies, strings.TrimSpace(p))
	}
	if c.ThemeDir == "" && c.WebDir != "" {
		c.ThemeDir = filepath.Join(c.WebDir, "themes")
	}
	if c.UploadDir == "" {
		exe, _ := os.Executable()
		c.UploadDir = defaultUploadDir(c.WebDir, exe)
	}
	if err := c.loadCompat(); err != nil {
		return nil, err
	}
	if c.Redis.Addr == "" {
		c.Redis.Addr = "127.0.0.1:6379"
	}
	if err := c.checkBackupDir(); err != nil {
		return nil, err
	}
	return c, nil
}

// defaultUploadDir 在不使用 systemd 工作目录的情况下也给出稳定的上传目录。
// 优先跟随绝对路径的 GOBOARD_WEB_DIR，否则使用可执行文件旁的 data/uploads。
func defaultUploadDir(webDir, executable string) string {
	if filepath.IsAbs(webDir) {
		return filepath.Join(filepath.Dir(webDir), "data", "uploads")
	}
	if executable != "" {
		if resolved, err := filepath.EvalSymlinks(executable); err == nil {
			executable = resolved
		}
		if filepath.IsAbs(executable) {
			return filepath.Join(filepath.Dir(executable), "data", "uploads")
		}
	}
	return filepath.Join("data", "uploads")
}

// configFile 是兼容配置的位置。旧安装没有该文件时按默认值（全部关闭）运行。
const configFile = "/etc/goboard/config.yaml"

// compatFile 只解析 config.yaml 中本版本支持的字段；其余配置仍来自环境变量，
// 以免把数据库密码等敏感项迁移到另一个文件。
type compatFile struct {
	Compat *struct {
		V2BoardAPI            *bool     `yaml:"v2board_api"`
		LegacySubscribe       *bool     `yaml:"legacy_subscribe"`
		LegacyCallback        *bool     `yaml:"legacy_callback"`
		V3boardMigration      *bool     `yaml:"v3board_migration"`
		LegacySessions        *bool     `yaml:"legacy_sessions"`
		LegacySessionDB       *int      `yaml:"legacy_session_db"`
		LegacySessionPrefixes *[]string `yaml:"legacy_session_prefixes"`
	} `yaml:"compat"`
	Redis *struct {
		Addr     *string `yaml:"addr"`
		Password *string `yaml:"password"`
	} `yaml:"redis"`
}

// loadCompat 读取 GOBOARD_CONFIG 指定或 /etc/goboard/config.yaml 的 compat/redis 段。
// 文件不存在时保持默认值；显式指定但读取失败时返回错误。
func (c *Config) loadCompat() error {
	path, explicit := strings.TrimSpace(os.Getenv("GOBOARD_CONFIG")), false
	if path == "" {
		path = configFile
	} else {
		explicit = true
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) && !explicit {
		if err := c.applyCompatEnv(); err != nil {
			return err
		}
		return c.Compat.normalize()
	}
	if err != nil {
		return fmt.Errorf("读取配置文件 %s 失败：%w", path, err)
	}
	var file compatFile
	if err := yaml.Unmarshal(data, &file); err != nil {
		return fmt.Errorf("配置文件 %s 的格式不正确", path)
	}
	if file.Compat != nil {
		setBool(&c.Compat.V2BoardAPI, file.Compat.V2BoardAPI)
		setBool(&c.Compat.LegacySubscribe, file.Compat.LegacySubscribe)
		setBool(&c.Compat.LegacyCallback, file.Compat.LegacyCallback)
		setBool(&c.Compat.V3boardMigration, file.Compat.V3boardMigration)
		setBool(&c.Compat.LegacySessions, file.Compat.LegacySessions)
		if file.Compat.LegacySessionDB != nil {
			c.Compat.LegacySessionDB = *file.Compat.LegacySessionDB
		}
		if file.Compat.LegacySessionPrefixes != nil {
			c.Compat.LegacySessionPrefixes = append([]string(nil), (*file.Compat.LegacySessionPrefixes)...)
		}
	}
	if file.Redis != nil {
		// 环境变量优先，便于容器或 systemd 在不改文件的情况下覆盖。
		if _, set := os.LookupEnv("GOBOARD_REDIS_ADDR"); !set && file.Redis.Addr != nil {
			c.Redis.Addr = *file.Redis.Addr
		}
		if _, set := os.LookupEnv("GOBOARD_REDIS_PASSWORD"); !set && file.Redis.Password != nil {
			c.Redis.Password = *file.Redis.Password
		}
	}
	if err := c.applyCompatEnv(); err != nil {
		return err
	}
	return c.Compat.normalize()
}

func setBool(dst *bool, src *bool) {
	if src != nil {
		*dst = *src
	}
}

// normalize 清理前缀并拒绝无法工作的组合，避免服务启动后才发现旧会话不会命中。
func (c *CompatConfig) normalize() error {
	if c.LegacySessionDB < 0 {
		return errors.New("compat.legacy_session_db 不能为负数")
	}
	prefixes := make([]string, 0, len(c.LegacySessionPrefixes))
	for _, p := range c.LegacySessionPrefixes {
		if p = strings.TrimSpace(p); p != "" {
			prefixes = append(prefixes, p)
		}
	}
	c.LegacySessionPrefixes = prefixes
	// legacy_session_prefixes 是可选的 Redis 回退配置。导入 GoBoard session
	// 表之后，旧的 Rust/App token 由 legacy_guid 校验，不需要再连接 Redis。
	return nil
}

// checkBackupDir 防止备份被网页访问：备份目录与网页目录不能互相包含。
func (c *Config) checkBackupDir() error {
	if c.BackupDir == "" || c.WebDir == "" {
		return nil
	}
	// 两端的目录可能是指向别处的符号链接
	for _, web := range []string{c.WebDir, filepath.Join(c.WebDir, "user"), filepath.Join(c.WebDir, "admin")} {
		for _, pair := range [][2]string{{web, c.BackupDir}, {c.BackupDir, web}} {
			inside, err := contains(pair[0], pair[1])
			if err != nil {
				return fmt.Errorf("检查 GOBOARD_BACKUP_DIR 与 GOBOARD_WEB_DIR 失败：%w", err)
			}
			if inside {
				return errors.New("GOBOARD_BACKUP_DIR 与 GOBOARD_WEB_DIR 不能互相包含，否则备份可能被公开访问")
			}
		}
	}
	if c.ThemeDir != "" {
		for _, pair := range [][2]string{{c.ThemeDir, c.BackupDir}, {c.BackupDir, c.ThemeDir}} {
			inside, err := contains(pair[0], pair[1])
			if err != nil {
				return fmt.Errorf("检查 GOBOARD_BACKUP_DIR 与 GOBOARD_THEME_DIR 失败：%w", err)
			}
			if inside {
				return errors.New("GOBOARD_BACKUP_DIR 与 GOBOARD_THEME_DIR 不能互相包含，否则备份可能被公开访问")
			}
		}
	}
	return nil
}

// contains 判断 path 是否为 dir 或在其中。逐级比较是否为同一个目录，不受符号链接和大小写影响；
// path 还不存在的部分按已存在的上级判断，dir 不存在时为 false。
func contains(dir, path string) (bool, error) {
	target, err := os.Stat(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if path, err = filepath.Abs(path); err != nil {
		return false, err
	}
	real, err := filepath.EvalSymlinks(path)
	for errors.Is(err, fs.ErrNotExist) && path != filepath.Dir(path) {
		path = filepath.Dir(path)
		real, err = filepath.EvalSymlinks(path)
	}
	for ; err == nil; real = filepath.Dir(real) {
		var info fs.FileInfo
		if info, err = os.Stat(real); err != nil {
			break
		}
		if os.SameFile(info, target) {
			return true, nil
		}
		if real == filepath.Dir(real) {
			return false, nil
		}
	}
	return false, err
}

// ParseDSN 解析连接串，并固定业务代码依赖的连接参数。
func ParseDSN(dsn string) (*mysql.Config, error) {
	cfg, err := mysql.ParseDSN(dsn)
	if err != nil {
		return nil, err
	}
	if cfg.DBName == "" {
		return nil, errors.New("缺少数据库名")
	}
	cfg.ParseTime = true
	cfg.Loc = time.UTC
	// 影响行数按匹配到的行计算，提交相同内容的修改不会被误判为记录不存在
	cfg.ClientFoundRows = true
	// 所有表都使用 utf8mb4；显式设置连接字符集，避免 emoji/JSON 文本以
	// latin1 或 utf8mb3 发送。保留调用方给出的 utf8mb4 collation。
	collation := cfg.Collation
	if !strings.HasPrefix(strings.ToLower(collation), "utf8mb4_") {
		collation = "utf8mb4_general_ci"
	}
	if err := cfg.Apply(mysql.Charset("utf8mb4", collation)); err != nil {
		return nil, err
	}
	// 在客户端拼接参数，省去每条语句的预处理往返
	cfg.InterpolateParams = true
	cfg.MultiStatements = false
	cfg.Timeout = cmp.Or(cfg.Timeout, 5*time.Second)
	cfg.ReadTimeout = cmp.Or(cfg.ReadTimeout, time.Minute)
	cfg.WriteTimeout = cmp.Or(cfg.WriteTimeout, time.Minute)
	if cfg.Params == nil {
		cfg.Params = map[string]string{}
	}
	cfg.Params["time_zone"] = "'+00:00'"
	return cfg, nil
}
