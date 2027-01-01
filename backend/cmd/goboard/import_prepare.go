package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"strings"

	"golang.org/x/term"

	"goboard/internal/bundle"
	"goboard/internal/compat"
	"goboard/internal/config"
	"goboard/internal/service"
)

// legacyPrepared holds everything opened before the target transaction: the
// verified bundle, optional temporary source database, settings and sessions.
type legacyPrepared struct {
	from            string
	label           string
	settings        map[string]string
	sessions        []compat.ExportedSession
	env             *service.V3BoardEnv
	manifest        *bundle.Manifest
	bundleData      *bundle.Bundle
	temp            *tempImportDB
	settingsUsed    bool
	sessionsUsed    bool
	sessionsSkipped bool
}

func (p *legacyPrepared) Close() {
	if p == nil {
		return
	}
	if p.temp != nil {
		if err := p.temp.drop(); err != nil {
			fmt.Fprintf(os.Stderr, "CẢNH BÁO: không xóa được database tạm %s: %v\n", p.temp.name, err)
		}
		p.temp = nil
	}
	if p.bundleData != nil {
		_ = p.bundleData.Close()
		p.bundleData = nil
	}
}

func loadPreparedSettings(prep *legacyPrepared, path string) error {
	settings, err := service.LoadLegacySettingsJSON(path)
	if err != nil {
		return err
	}
	if len(settings) == 0 {
		fmt.Println("CẢNH BÁO: settings.json không có mục nào; sẽ bỏ qua cấu hình.")
		return nil
	}
	prep.settings, prep.settingsUsed = settings, true
	return nil
}

func prepareLegacyImport(ctx context.Context, cfg *config.Config, o *legacyImportOptions) (*legacyPrepared, error) {
	prep := &legacyPrepared{}
	ok := false
	defer func() {
		if !ok {
			prep.Close()
		}
	}()

	from := strings.TrimSpace(o.from)
	if from == "" && o.bundlePath == "" && o.sqlFile == "" {
		from = strings.TrimSpace(os.Getenv("GOBOARD_IMPORT_FROM"))
	}
	if from != "" && (o.bundlePath != "" || o.sqlFile != "") {
		return nil, errors.New("--from 不能与 --bundle/--sql 同时使用")
	}
	if o.bundlePath != "" && o.sqlFile != "" {
		return nil, errors.New("--bundle 与 --sql 不能同时使用")
	}
	if from != "" {
		switch {
		case hasSuffixFold(from, ".tar.gz"), hasSuffixFold(from, ".tgz"):
			if o.sqlFile != "" {
				return nil, errors.New("--from 的 bundle 与 --sql 冲突")
			}
			o.bundlePath, from = from, ""
		case hasSuffixFold(from, ".sql.gz"), hasSuffixFold(from, ".sql"):
			if o.bundlePath != "" {
				return nil, errors.New("--from 的 SQL 与 --bundle 冲突")
			}
			o.sqlFile, from = from, ""
		}
	}
	if from == "" && o.bundlePath == "" && o.sqlFile == "" {
		terminal := term.IsTerminal(int(os.Stdin.Fd()))
		if !terminal {
			return nil, errors.New("请用 --from/--bundle/--sql 指定旧面板数据；非交互模式不能询问数据库")
		}
		prompted, err := (&legacyPrompt{}).ask(ctx)
		if err != nil {
			return nil, err
		}
		from = strings.TrimSpace(prompted)
	}
	if from != "" {
		prep.from = from
		prep.label = sourceLabel(from)
		if sameMySQLDatabase(from, cfg.MySQL) {
			return nil, errors.New("源数据库与 GoBoard 目标数据库是同一个库，已拒绝执行")
		}
	}

	if o.bundlePath != "" {
		data, err := bundle.Open(o.bundlePath)
		if err != nil {
			return nil, err
		}
		prep.bundleData = data
		prep.manifest = &data.Manifest
		prep.label = "bundle: " + o.bundlePath
	}
	if o.sqlFile != "" {
		info, err := os.Stat(o.sqlFile)
		if err != nil {
			return nil, fmt.Errorf("SQL 文件不存在：%w", err)
		}
		if !info.Mode().IsRegular() {
			return nil, errors.New("SQL 路径不是普通文件")
		}
		prep.label = "SQL dump: " + o.sqlFile
	}

	if o.v3boardEnv != "" {
		env, err := service.ReadV3BoardEnv(o.v3boardEnv)
		if err != nil {
			return nil, err
		}
		prep.env = env
	}

	// Settings: a verified bundle is authoritative. --settings-json may only
	// fill the gap when the bundle was intentionally built with --skip-settings.
	if prep.bundleData != nil {
		switch {
		case prep.bundleData.HasSettings && o.settingsJSON != "":
			return nil, errors.New("bundle 已包含 settings.json，不能再传 --settings-json")
		case prep.bundleData.HasSettings:
			if err := loadPreparedSettings(prep, prep.bundleData.SettingsJSON); err != nil {
				return nil, err
			}
		case o.settingsJSON != "":
			if err := loadPreparedSettings(prep, o.settingsJSON); err != nil {
				return nil, err
			}
		}
	} else if o.settingsJSON != "" {
		if err := loadPreparedSettings(prep, o.settingsJSON); err != nil {
			return nil, err
		}
	}

	redisFlags := o.redisAddr != "" || o.redisPassword != "" || o.redisDB >= 0 || len(o.redisPrefixes) > 0
	if o.sessionsJSON != "" && redisFlags {
		return nil, errors.New("--sessions-json 与 --redis-* 不能同时使用")
	}
	if o.skipSessions && (o.sessionsJSON != "" || redisFlags) {
		return nil, errors.New("--skip-sessions 不能与 --sessions-json/--redis-* 同时使用")
	}
	if !o.skipSessions && prep.bundleData != nil && prep.bundleData.HasSessions && (o.sessionsJSON != "" || redisFlags) {
		return nil, errors.New("bundle 已包含 sessions.json，不能再传入另一个会话来源")
	}
	switch {
	case o.skipSessions:
		// Databases-only migration; the caller prints a warning and the admin
		// keeps the old Redis fallback until sessions are migrated later.
		prep.sessionsSkipped = true
	case o.sessionsJSON != "":
		sessions, err := service.LoadLegacySessionsJSON(o.sessionsJSON)
		if err != nil {
			return nil, err
		}
		prep.sessions, prep.sessionsUsed = sessions, true
		fmt.Printf("sessions.json：%d key\n", len(sessions))
	case redisFlags:
		sessions, err := exportRedisSessions(ctx, o, prep.env)
		if err != nil {
			return nil, err
		}
		prep.sessions, prep.sessionsUsed = sessions, true
	case prep.bundleData != nil && prep.bundleData.HasSessions:
		sessions, err := service.LoadLegacySessionsJSON(prep.bundleData.SessionsJSON)
		if err != nil {
			return nil, err
		}
		prep.sessions, prep.sessionsUsed = sessions, true
		fmt.Printf("sessions.json (bundle)：%d key\n", len(sessions))
	case prep.env != nil:
		sessions, err := exportRedisSessions(ctx, o, prep.env)
		if err != nil {
			return nil, err
		}
		prep.sessions, prep.sessionsUsed = sessions, true
	}

	if prep.bundleData != nil || o.sqlFile != "" {
		dump := o.sqlFile
		if prep.bundleData != nil {
			dump = prep.bundleData.DatabaseSQL
		}
		temp, err := createTempImportDB(ctx, cfg)
		if err != nil {
			return nil, err
		}
		prep.temp = temp
		if err := temp.loadSQL(ctx, cfg, dump); err != nil {
			return nil, err
		}
		prep.from = temp.dsn
	}

	if prep.from == "" {
		return nil, errors.New("没有可导入的数据源")
	}
	ok = true
	return prep, nil
}

func hasSuffixFold(s, suffix string) bool {
	return strings.HasSuffix(strings.ToLower(s), suffix)
}

func exportRedisSessions(ctx context.Context, o *legacyImportOptions, env *service.V3BoardEnv) ([]compat.ExportedSession, error) {
	addr := strings.TrimSpace(o.redisAddr)
	db := o.redisDB
	prefixes := append([]string(nil), o.redisPrefixes...)
	password := o.redisPassword
	if password == "" {
		password = os.Getenv("GOBOARD_IMPORT_REDIS_PASSWORD")
	}
	if env != nil {
		if addr == "" {
			addr = env.RedisAddr
		}
		if db < 0 {
			db = env.LegacySessionDB
		}
		if len(prefixes) == 0 {
			prefixes = append(prefixes, env.LegacySessionPrefixes...)
		}
		if password == "" {
			password = env.RedisPassword
		}
	}
	if addr == "" {
		return nil, errors.New("需要 --redis-addr，或通过 --v3board-env 指定包含 Redis 配置的 .env")
	}
	if len(prefixes) == 0 {
		return nil, errors.New("需要 --redis-prefix（可重复），或通过 --v3board-env 推导")
	}
	if db < 0 {
		db = 1
	}
	if _, _, err := net.SplitHostPort(addr); err != nil {
		addr = net.JoinHostPort(strings.Trim(addr, "[]"), "6379")
	}
	fmt.Printf("Đọc phiên Redis %s DB %d, prefix %s (chỉ đọc, không in mật khẩu)\n", addr, db, prefixes[0])
	sessions, err := compat.ExportSessions(ctx, config.RedisConfig{Addr: addr, Password: password}, db, prefixes)
	if err != nil {
		return nil, fmt.Errorf("读取旧会话 Redis 失败：%w", err)
	}
	if len(sessions) == 0 {
		fmt.Println("CẢNH BÁO: Redis không trả về key USER_SESSIONS_* nào.")
	}
	return sessions, nil
}
