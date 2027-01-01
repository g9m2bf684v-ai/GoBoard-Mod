package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"reflect"
	"strings"

	"github.com/go-sql-driver/mysql"
	"golang.org/x/term"

	"goboard/internal/compat"
	"goboard/internal/config"
	"goboard/internal/legacy"
	"goboard/internal/service"
	"goboard/internal/store"
)

// legacyImportOptions 是 goboard import 的命令行参数。
type legacyImportOptions struct {
	from         string
	confirmed    bool
	dryRun       bool
	v3boardEnv   string
	settingsJSON string
	// bundlePath, sqlFile and the --from auto-detection feed prepareLegacyImport.
	bundlePath    string
	sqlFile       string
	sessionsJSON  string
	redisAddr     string
	redisDB       int
	redisPassword string
	redisPrefixes []string
	// allowDuplicateEmail is error (default), skip or rename.
	allowDuplicateEmail string
	unmappedOut         string
	skipSessions        bool
}

// legacyImport 是一次导入，from 是旧面板的 SQLite 文件、MySQL 连接串或临时库 DSN。
type legacyImport struct {
	from            string
	importer        *service.Importer
	settings        map[string]string
	sessions        []compat.ExportedSession
	duplicatePolicy service.DuplicateEmailPolicy
}

// importLegacy 从 Xboard/V2Board/V3Board 导入数据。支持直接 DSN、bundle
// .tar.gz、散文件 .sql/.sql.gz、sessions.json 以及只读 Redis 快照。
func importLegacy(o legacyImportOptions) error {
	if o.dryRun && o.confirmed {
		return errors.New("--dry-run 与 --yes 不能同时使用")
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	policy, err := service.ParseDuplicateEmailPolicy(service.DuplicateEmailPolicy(o.allowDuplicateEmail))
	if err != nil {
		return err
	}
	ctx, stop := interruptible()
	defer stop()

	prep, err := prepareLegacyImport(ctx, cfg, &o)
	if err != nil {
		return err
	}
	defer prep.Close()

	if prep.manifest != nil {
		fmt.Printf("Bundle: source_panel=%s, DB=%s, settings=%s, sessions=%s\n",
			prep.manifest.SourcePanel, prep.manifest.DBName,
			yesNo(prep.manifest.HasSettings), yesNo(prep.manifest.HasSessions))
		for _, warning := range prep.manifest.Warnings {
			fmt.Printf("CẢNH BÁO (bundle): %s\n", warning)
		}
	}
	if prep.env != nil {
		printCompatHint(ctx, prep.env)
	}
	if prep.settingsUsed {
		fmt.Printf("Settings JSON: %d mục\n", len(prep.settings))
	}
	if !prep.sessionsUsed {
		if prep.sessionsSkipped {
			fmt.Println("CẢNH BÁO: đã bỏ qua phiên theo --skip-sessions; giữ Redis fallback cho đến khi import bổ sung.")
		} else {
			fmt.Println("CẢNH BÁO: không có sessions.json/Redis; khách trên App cũ sẽ cần Redis fallback hoặc đăng nhập lại.")
		}
	}

	if o.dryRun {
		return runImportDryRun(ctx, cfg, prep, policy)
	}
	if o.confirmed {
		fmt.Println("提示：请先停止 GoBoard，并用 goboard backup（或 mysqldump）备份 DB 目标后再导入。")
	}
	terminal := term.IsTerminal(int(os.Stdin.Fd()))

	return withStoreConfigLoaded(cfg, func(ctx context.Context, s *store.Store, _ *config.Config) error {
		settingsStore, err := service.NewSettingsStore(ctx, s)
		if err != nil {
			return err
		}
		run := legacyImport{
			from: prep.from, importer: service.NewImporter(s, settingsStore), settings: prep.settings,
			sessions: prep.sessions, duplicatePolicy: policy,
		}
		report, err := run.execute(ctx, o.confirmed)
		if err != nil {
			return err
		}
		run.print(report)
		if n := importedDevices(report); n > 0 {
			fmt.Printf("\nCẢNH BÁO: đã xử lý %d thiết bị V3Board. Trước khi start GoBoard phải bật compat.v3board_migration: true, nếu không scheduler có thể tự kick thiết bị cũ lúc khởi động.\n", n)
		}
		if !o.confirmed {
			fmt.Println("\n以上是检查结果，还没有写入数据")
			if !terminal {
				fmt.Println("加上 --yes 导入")
				return nil
			}
			fmt.Print("请先停止旧面板和 GoBoard，再开始导入。现在导入吗？[y/N]：")
			answer, err := readLine(ctx, os.Stdin)
			if err != nil {
				return err
			}
			if !strings.EqualFold(answer, "y") && !strings.EqualFold(answer, "yes") {
				return errCanceled
			}
			imported, err := run.execute(ctx, true)
			if err != nil {
				return err
			}
			if !reflect.DeepEqual(imported, report) {
				fmt.Println("\n检查之后旧面板的数据有变化，实际导入的结果：")
				run.print(imported)
			}
			report = imported
			o.confirmed = true
		}
		if err := run.verify(ctx, s); err != nil {
			return err
		}
		printPostMigrationSummary(prep, report)
		if len(report.UnmappedExternal) > 0 {
			path := unmappedReportPath(cfg, o)
			if written, err := writeUnmappedExternalReport(path, prep, report.UnmappedExternal); err != nil {
				fmt.Printf("CẢNH BÁO: không ghi được báo cáo external node: %v\n", err)
			} else {
				fmt.Printf("\nĐã ghi báo cáo external node chưa map được: %s (chmod 600)\n", written)
			}
		}
		printPostImportCompat(prep, report)
		if prep.sessionsUsed {
			fmt.Println("\n导入完成。Phiên Redis đã được lưu vào bảng session; có thể tắt Redis cũ sau khi kiểm tra App.")
		} else if prep.sessionsSkipped {
			fmt.Println("\n导入完成。Đã bỏ qua phiên theo --skip-sessions: hãy giữ Redis cũ và bật compat.legacy_sessions + legacy_session_prefixes.")
		} else {
			fmt.Println("\n导入完成。Chưa có sessions.json/Redis: hãy giữ Redis cũ và bật compat.legacy_sessions + legacy_session_prefixes, hoặc import bổ sung phiên.")
		}
		return nil
	})
}

func yesNo(value bool) string {
	if value {
		return "có"
	}
	return "không"
}

func importCount(report *service.ImportReport, name string) (read, imported int) {
	if report == nil {
		return 0, 0
	}
	for _, c := range report.Counts {
		if c.Name == name {
			return c.Read, c.Imported
		}
	}
	return 0, 0
}

// importedDevices 返回 importer 报告中的设备数，用于提醒必须开启
// compat.v3board_migration，否则开机 sweep 可能释放迁移来的在线设备。
func importedDevices(report *service.ImportReport) int {
	for _, c := range report.Counts {
		if c.Name == "设备" {
			return c.Imported
		}
	}
	return 0
}

// execute 每次重新打开旧面板的数据库，读取最新的数据。
func (i legacyImport) execute(ctx context.Context, commit bool) (*service.ImportReport, error) {
	if i.settings != nil {
		i.importer.SetLegacyConfig(i.settings)
	}
	if i.duplicatePolicy != "" {
		if err := i.importer.SetDuplicateEmailPolicy(i.duplicatePolicy); err != nil {
			return nil, err
		}
	}
	i.importer.SetLegacySessions(i.sessions)
	source, err := legacy.Open(ctx, i.from)
	if err != nil {
		return nil, err
	}
	defer source.Close()
	return i.importer.Run(ctx, source, commit)
}

// verify 在导入提交后重新打开源库，打印主表行数对照。
func (i legacyImport) verify(ctx context.Context, s *store.Store) error {
	source, err := legacy.Open(ctx, i.from)
	if err != nil {
		return err
	}
	defer source.Close()
	pairs, err := service.VerifyImportCounts(ctx, source, s)
	if err != nil {
		return err
	}
	fmt.Println("\n=== Hậu kiểm: số dòng nguồn → đích ===")
	fmt.Printf("  %-24s %-24s %10s %10s\n", "Nguồn", "Đích", "Nguồn", "Đích")
	for _, p := range pairs {
		target := "?"
		if p.Target >= 0 {
			target = fmt.Sprintf("%d", p.Target)
		}
		fmt.Printf("  %-24s %-24s %10d %10s\n", p.SourceTable, p.TargetTable, p.Source, target)
	}
	fmt.Println("Chênh lệch có thể do bản ghi không hỗ trợ/trùng bị bỏ qua, hoặc do tài khoản admin tạo lúc cài đặt; xem phần 需要注意 ở trên.")
	return nil
}

func (legacyImport) print(report *service.ImportReport) {
	fmt.Println()
	for _, c := range report.Counts {
		if c.Read == 0 {
			continue
		}
		fmt.Printf("%s：共 %d，导入 %d\n", c.Name, c.Read, c.Imported)
	}
	if len(report.Notes) > 0 {
		fmt.Println("\n需要注意：")
	}
	for _, n := range report.Notes {
		fmt.Printf("- %s：%d 个，如%s\n", n.Text, n.Count, strings.Join(n.Examples, "、"))
	}
	fmt.Println("\n不会导入：后台路径、节点证书、插件、旧面板自身的运行日志。")
	fmt.Println("系统设置（server_token、SMTP、支付、Telegram、app_name/app_url/subscribe_url…）通过 bundle 的 settings.json 或 --settings-json 导入；缺失的密钥不会被覆盖。")
	fmt.Println("外部节点 v2_server_external 会转换基本字段；无法安全转换的记录写入 unmapped_external_nodes.json。")
}

// printCompatHint 输出 compat 配置并尝试以只读方式 ping Redis。密码不会打印。
func printCompatHint(ctx context.Context, env *service.V3BoardEnv) {
	fmt.Println("\n=== Cấu hình compat gợi ý (dán vào /etc/goboard/config.yaml) ===")
	fmt.Print(env.CompatYAML())
	if env.RedisPasswordSet {
		fmt.Println("\nLưu ý: .env có REDIS_PASSWORD; điền redis.password hoặc GOBOARD_REDIS_PASSWORD (không in giá trị ra màn hình).")
	}
	legacyStore, err := compat.OpenStore(ctx,
		config.CompatConfig{LegacySessions: true, LegacySessionDB: env.LegacySessionDB, LegacySessionPrefixes: env.LegacySessionPrefixes},
		config.RedisConfig{Addr: env.RedisAddr, Password: env.RedisPassword})
	if err != nil {
		fmt.Printf("CẢNH BÁO: chưa kết nối được Redis V3Board: %v\n", err)
		return
	}
	if legacyStore != nil {
		defer legacyStore.Close()
		fmt.Println("Redis V3Board: kết nối OK (chỉ đọc).")
		if counter, ok := legacyStore.(interface {
			CountSessions(context.Context) (int, error)
		}); ok {
			n, err := counter.CountSessions(ctx)
			if err != nil {
				fmt.Printf("CẢNH BÁO: không đọc được số key USER_SESSIONS_*: %v\n", err)
			} else if n == 0 {
				fmt.Println("CẢNH BÁO: 0 key USER_SESSIONS_* — kiểm tra legacy_session_db/legacy_session_prefixes hoặc chưa có ai đăng nhập.")
			} else {
				prefix := ""
				if len(env.LegacySessionPrefixes) > 0 {
					prefix = env.LegacySessionPrefixes[0]
				}
				fmt.Printf("Redis V3Board: %d key USER_SESSIONS_* (prefix %s).\n", n, prefix)
			}
		}
	}
}

// runImportDryRun 是真正的只读 dry-run：不打开带迁移的 store.Open，也不调用
// Importer.Run。只读源库、检查 schema/重复键/行数，并只读检查目标库是否为空。
func runImportDryRun(ctx context.Context, cfg *config.Config, prep *legacyPrepared, policy service.DuplicateEmailPolicy) error {
	fmt.Println("\n=== DRY-RUN: chỉ đọc nguồn, KHÔNG ghi DB đích ===")
	fmt.Printf("Nguồn: %s\n", prep.label)
	if prep.manifest != nil {
		fmt.Printf("source_panel: %s\n", prep.manifest.SourcePanel)
	}
	if prep.settingsUsed {
		fmt.Printf("Settings JSON: %d mục\n", len(prep.settings))
	} else {
		fmt.Println("Settings JSON: không có (importer sẽ đọc v2_settings nếu nguồn Xboard có bảng này)")
	}
	if prep.sessionsUsed {
		keys, sessions := service.LegacySessionStats(prep.sessions)
		fmt.Printf("Phiên Redis sẽ import: %d key, %d session GUID\n", keys, sessions)
	} else if prep.sessionsSkipped {
		fmt.Println("Phiên Redis: bỏ qua theo --skip-sessions")
	} else {
		fmt.Println("Phiên Redis: không có nguồn (App cũ sẽ cần Redis fallback hoặc đăng nhập lại)")
	}
	fmt.Printf("Chính sách email trùng: %s\n", policy)

	source, err := legacy.Open(ctx, prep.from)
	if err != nil {
		return err
	}
	defer source.Close()
	validation, err := service.ValidateLegacyImportWithOptions(ctx, source, service.LegacyImportOptions{DuplicateEmails: policy})
	if err != nil {
		return err
	}
	warnings := append([]string(nil), validation.Warnings...)
	hasSourceSettings := false
	if exists, existsErr := source.Exists(ctx, "v2_settings"); existsErr == nil && exists {
		if n, countErr := source.Count(ctx, "v2_settings"); countErr == nil && n > 0 {
			hasSourceSettings = true
		}
	}
	if !prep.settingsUsed && !hasSourceSettings {
		warnings = append(warnings, "thiếu settings.json và bảng v2_settings: cần nhập lại server_token, SMTP/thanh toán/Telegram và app_name/app_url/subscribe_url")
	}
	if !prep.sessionsUsed {
		if prep.sessionsSkipped {
			warnings = append(warnings, "đã bỏ qua phiên cũ theo --skip-sessions: phải giữ Redis fallback")
		} else {
			warnings = append(warnings, "thiếu phiên cũ: khách App sẽ đăng xuất nếu không bật Redis fallback")
		}
	} else if _, sessions := service.LegacySessionStats(prep.sessions); sessions == 0 {
		warnings = append(warnings, "sessions.json/Redis không có GUID hợp lệ để import")
	}

	var blockers []string
	var targetErr error
	target, err := store.Connect(cfg.MySQL, cfg.MaxDBConns)
	if err != nil {
		targetErr = err
	} else {
		defer target.DB.Close()
		if err := target.DB.PingContext(ctx); err != nil {
			targetErr = err
		} else if blockers, err = service.TargetImportBlockers(ctx, target); err != nil {
			targetErr = err
		}
	}
	fmt.Println("\nBảng nguồn → số dòng:")
	for _, c := range validation.Counts {
		fmt.Printf("  %-32s %10d\n", c.Name, c.Read)
		if c.Name == "v2_user_devices" && c.Read > 0 {
			fmt.Printf("  ! Có %d thiết bị V3Board: bắt buộc bật compat.v3board_migration: true trước khi start GoBoard để không bị sweep/kick lúc boot.\n", c.Read)
		}
	}
	if len(validation.Issues) > 0 {
		fmt.Println("\nLỖI:")
		for _, issue := range validation.Issues {
			fmt.Println("  - " + issue)
		}
	}
	if len(warnings) > 0 {
		fmt.Println("\nCẢNH BÁO:")
		for _, warning := range warnings {
			fmt.Println("  - " + warning)
		}
	}
	if targetErr != nil {
		fmt.Printf("\nCẢNH BÁO: không kiểm tra được DB đích: %v\n", targetErr)
		validation.Issues = append(validation.Issues, "không kiểm tra được DB đích")
	} else if len(blockers) > 0 {
		fmt.Println("\nDB đích đang có dữ liệu (import sẽ từ chối):")
		for _, blocker := range blockers {
			fmt.Println("  - " + blocker)
		}
		validation.Issues = append(validation.Issues, "DB đích chưa trống")
	}
	if len(validation.Issues) > 0 {
		fmt.Printf("\nDRY-RUN: có %d lỗi cần xử lý trước khi chạy thật.\n", len(validation.Issues))
		return fmt.Errorf("dry-run phát hiện %d lỗi", len(validation.Issues))
	}
	fmt.Println("\nDRY-RUN OK. Chưa ghi bất kỳ dữ liệu nào vào DB đích.")
	fmt.Println("Bước tiếp theo: backup DB đích, stop goboard, chạy lại với --yes, sau đó start goboard.")
	return nil
}

// sameMySQLDatabase 防止把 GoBoard 目标库同时当成旧面板源库导入自己。
func sameMySQLDatabase(from string, target *mysql.Config) bool {
	if _, err := os.Stat(from); err == nil {
		return false
	}
	source, err := config.ParseDSN(from)
	if err != nil {
		return false
	}
	return source.Net == target.Net && strings.EqualFold(source.Addr, target.Addr) && strings.EqualFold(source.DBName, target.DBName)
}

// sourceLabel 只输出非敏感的源库标识，绝不把 DSN 密码写进日志。
func sourceLabel(from string) string {
	if _, err := os.Stat(from); err == nil {
		return "SQLite: " + from
	}
	if cfg, err := config.ParseDSN(from); err == nil {
		return fmt.Sprintf("MySQL: %s @ %s", cfg.DBName, cfg.Addr)
	}
	return "旧面板数据库"
}

// legacyPrompt 询问旧面板的数据库，已输入的内容在连接失败后作为默认值。
type legacyPrompt struct {
	kind, path, host, port, name, user string
}

// ask 重复询问，直到能够连接。
func (p *legacyPrompt) ask(ctx context.Context) (string, error) {
	for {
		from, err := p.read(ctx)
		if err != nil {
			return "", err
		}
		source, err := legacy.Open(ctx, from)
		if err == nil {
			return from, source.Close()
		}
		if ctx.Err() != nil {
			return "", errCanceled
		}
		fmt.Printf("\n%v\n请重新输入\n\n", err)
	}
}

func (p *legacyPrompt) read(ctx context.Context) (string, error) {
	for {
		if err := p.line(ctx, "旧面板的数据库类型，1 为 MySQL，2 为 SQLite", &p.kind, "1"); err != nil {
			return "", err
		}
		switch p.kind {
		case "1":
			return p.readMySQL(ctx)
		case "2":
			err := p.line(ctx, "SQLite 文件的路径", &p.path, "")
			return p.path, err
		default:
			p.kind = ""
		}
	}
}

func (p *legacyPrompt) readMySQL(ctx context.Context) (string, error) {
	for _, field := range []struct {
		label    string
		value    *string
		fallback string
	}{{"MySQL 地址", &p.host, "127.0.0.1"}, {"MySQL 端口", &p.port, "3306"}, {"数据库名", &p.name, ""}, {"MySQL 用户名", &p.user, ""}} {
		if err := p.line(ctx, field.label, field.value, field.fallback); err != nil {
			return "", err
		}
	}
	password, err := p.password(ctx)
	if err != nil {
		return "", err
	}
	cfg := mysql.NewConfig()
	cfg.Net, cfg.Addr = "tcp", net.JoinHostPort(strings.Trim(p.host, "[]"), p.port)
	cfg.DBName, cfg.User, cfg.Passwd = p.name, p.user, password
	return cfg.FormatDSN(), nil
}

// line 询问一项，直接回车时使用上次输入的内容或 fallback，都没有时重新询问。
func (*legacyPrompt) line(ctx context.Context, label string, value *string, fallback string) error {
	fallback = cmp.Or(*value, fallback)
	if fallback != "" {
		label += " [" + fallback + "]"
	}
	for {
		fmt.Print(label + "：")
		answer, err := readLine(ctx, os.Stdin)
		if err != nil {
			return err
		}
		if *value = cmp.Or(answer, fallback); *value != "" {
			return nil
		}
	}
}

// password 读取密码，不显示输入的内容。
func (*legacyPrompt) password(ctx context.Context) (string, error) {
	fd := int(os.Stdin.Fd())
	state, err := term.GetState(fd)
	if err != nil {
		return "", err
	}
	fmt.Print("MySQL 密码（输入时不显示）：")
	defer fmt.Println()
	type result struct {
		password []byte
		err      error
	}
	done := make(chan result, 1)
	go func() {
		password, err := term.ReadPassword(fd)
		done <- result{password, err}
	}()
	select {
	case <-ctx.Done():
		// 读取仍在等待，由这里恢复显示
		_ = term.Restore(fd, state)
		return "", errCanceled
	case r := <-done:
		if r.err != nil {
			return "", errCanceled
		}
		return string(r.password), nil
	}
}
