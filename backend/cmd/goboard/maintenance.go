package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"

	"goboard/internal/config"
	"goboard/internal/service"
	"goboard/internal/store"
)

// stringListFlag collects a repeatable (or comma-separated) CLI option.
type stringListFlag []string

func (s *stringListFlag) String() string { return strings.Join(*s, ",") }

func (s *stringListFlag) Set(value string) error {
	for _, part := range strings.Split(value, ",") {
		if part = strings.TrimSpace(part); part != "" {
			*s = append(*s, part)
		}
	}
	return nil
}

// maintenanceCommand 返回 args 对应的维护命令，不是维护命令或参数不正确时返回 nil。
func maintenanceCommand(args []string) func() error {
	if len(args) == 0 {
		return nil
	}
	flags := flag.NewFlagSet(args[0], flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	var command func() error
	valid := func() bool { return true }
	switch args[0] {
	case "backup":
		command = runBackup
	case "backup-settings":
		o := &backupSettingsOptions{set: map[string]bool{}}
		bindBackupSettingsFlags(flags, o)
		command = func() error { return runBackupSettings(o, flags) }
	case "restore":
		o := &restoreOptions{}
		flags.StringVar(&o.file, "file", "", "要恢复的备份文件")
		flags.BoolVar(&o.confirmed, "yes", false, "确认替换数据库")
		command = func() error { return runRestore(o) }
	case "clear-users":
		days := flags.Int("days", 30, "")
		confirmed := flags.Bool("yes", false, "")
		valid = func() bool { return *days >= 1 }
		command = func() error { return clearUsers(*days, *confirmed) }
	case "reset-subscriptions":
		after := flags.Int64("after", 0, "")
		valid = func() bool { return *after >= 0 }
		command = func() error { return resetSubscriptions(*after) }
	case "import":
		var o legacyImportOptions
		var prefixes stringListFlag
		flags.StringVar(&o.from, "from", "", "旧面板 SQLite 或 MySQL DSN")
		flags.BoolVar(&o.confirmed, "yes", false, "确认写入目标库")
		flags.BoolVar(&o.dryRun, "dry-run", false, "只做只读检查，不写目标库")
		flags.StringVar(&o.v3boardEnv, "v3board-env", "", "V3Board .env 路径，用于推导 compat Redis 配置")
		flags.StringVar(&o.settingsJSON, "settings-json", "", "V3Board config/v2board.php 导出的 settings.json")
		flags.StringVar(&o.bundlePath, "bundle", "", "panel-to-goboard-backup .tar.gz bundle")
		flags.StringVar(&o.sqlFile, "sql", "", "旧面板 .sql/.sql.gz dump")
		flags.StringVar(&o.sessionsJSON, "sessions-json", "", "sessions.json (bundle 布局或 JSON Lines)")
		flags.StringVar(&o.redisAddr, "redis-addr", "", "旧会话 Redis host:port（直接只读导出）")
		flags.IntVar(&o.redisDB, "redis-db", -1, "旧会话 Redis DB（默认 1）")
		flags.Var(&prefixes, "redis-prefix", "旧会话 Redis 前缀，可重复")
		flags.StringVar(&o.redisPassword, "redis-password", "", "旧会话 Redis 密码；建议使用 GOBOARD_IMPORT_REDIS_PASSWORD")
		flags.StringVar(&o.allowDuplicateEmail, "allow-duplicate-email", string(service.DuplicateEmailError), "重复邮箱处理: error|skip|rename")
		flags.StringVar(&o.unmappedOut, "unmapped-out", "", "unmapped_external_nodes.json 输出路径")
		flags.BoolVar(&o.skipSessions, "skip-sessions", false, "不导入旧登录会话（需要保留 Redis fallback）")
		command = func() error {
			o.redisPrefixes = []string(prefixes)
			return importLegacy(o)
		}
	default:
		return nil
	}
	if flags.Parse(args[1:]) != nil || flags.NArg() > 0 || !valid() {
		return nil
	}
	return command
}

func backupConfig(cfg *config.Config) service.BackupConfig {
	return service.BackupConfig{Dir: cfg.BackupDir, Program: cfg.MySQLDump, RestoreProgram: cfg.MySQLClient, MySQL: cfg.MySQL}
}

func interruptible() (context.Context, context.CancelFunc) {
	return signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
}

// runBackup 不执行迁移：升级前用新版本备份时，不能先改动表结构。
func runBackup() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	ctx, stop := interruptible()
	defer stop()
	s, err := store.Connect(cfg.MySQL, cfg.MaxDBConns)
	if err != nil {
		return err
	}
	defer s.DB.Close()
	settings, err := service.NewSettingsStore(ctx, s)
	if err != nil {
		return err
	}
	backups := service.NewBackups(settings)
	backups.Configure(backupConfig(cfg))
	if err := backups.CheckUser(os.Geteuid()); err != nil {
		return err
	}
	backup, err := backups.Create(ctx)
	if backup != nil {
		fmt.Printf("已保存到 %s（%d 字节）\n", backups.Path(backup.Name), backup.Size)
		if backup.Upload == service.UploadDone {
			fmt.Println("已上传到存储服务")
		}
	}
	return err
}

func withUsers(run func(ctx context.Context, users *service.Users) error) error {
	return withStore(func(ctx context.Context, s *store.Store) error { return run(ctx, service.NewUsers(s, nil)) })
}

func withStore(run func(ctx context.Context, s *store.Store) error) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	return withStoreConfigLoaded(cfg, func(ctx context.Context, s *store.Store, _ *config.Config) error {
		return run(ctx, s)
	})
}

// withStoreConfigLoaded 使用已经加载的配置打开目标库并执行迁移。导入命令需要
// 在打开前比较源/目标 DSN，避免把同一个库当成源库导入自己。
func withStoreConfigLoaded(cfg *config.Config, run func(ctx context.Context, s *store.Store, cfg *config.Config) error) error {
	// 导入等大事务的提交和回滚可能超过一分钟，不限读写时间，需要时按 Ctrl+C 结束
	cfg.MySQL.ReadTimeout, cfg.MySQL.WriteTimeout = 0, 0
	ctx, stop := interruptible()
	defer stop()
	s, err := store.Open(ctx, cfg.MySQL, cfg.MaxDBConns)
	if err != nil {
		return err
	}
	defer s.DB.Close()
	return run(ctx, s, cfg)
}

func clearUsers(days int, confirmed bool) error {
	return withUsers(func(ctx context.Context, users *service.Users) error {
		ids, examples, err := users.Idle(ctx, days)
		if err != nil {
			return err
		}
		fmt.Printf("注册超过 %d 天、从未登录，且没有套餐、流量、余额、订单和其他记录的用户有 %d 个\n", days, len(ids))
		if len(ids) == 0 {
			return nil
		}
		fmt.Println("例如：" + strings.Join(examples, "、"))
		if !confirmed {
			if err := confirm(ctx, os.Stdin, "删除后无法恢复", len(ids)); err != nil {
				return err
			}
		}
		deleted, err := users.DeleteIdle(ctx, days, ids)
		fmt.Printf("已删除 %d 个用户\n", deleted)
		return err
	})
}

func resetSubscriptions(after int64) error {
	return withUsers(func(ctx context.Context, users *service.Users) error {
		ids, err := users.After(ctx, after)
		if err != nil {
			return err
		}
		if after == 0 {
			fmt.Printf("将更换全部 %d 个用户的订阅地址和 UUID\n", len(ids))
		} else {
			fmt.Printf("将更换 ID 大于 %d 的 %d 个用户的订阅地址和 UUID\n", after, len(ids))
		}
		if len(ids) == 0 {
			return nil
		}
		if err := confirm(ctx, os.Stdin, "现有的订阅地址和连接将全部失效，用户需要重新导入订阅", len(ids)); err != nil {
			return err
		}
		done, err := users.ResetCredentials(ctx, ids)
		fmt.Printf("已更换 %d 个用户\n", done)
		if err != nil && done > 0 {
			fmt.Printf("没有全部完成。只更换剩余的用户：goboard reset-subscriptions --after %d\n不加 --after 时，已更换的用户会再次更换\n", ids[done-1])
		}
		return err
	})
}

// confirm 要求输入用户数确认，避免误操作。
func confirm(ctx context.Context, in io.Reader, warning string, count int) error {
	fmt.Printf("%s。输入用户数 %d 确认：", warning, count)
	answer, err := readLine(ctx, in)
	if err == nil && answer != strconv.Itoa(count) {
		return errCanceled
	}
	return err
}

// readLine 读取一行，去掉首尾空格。ctx 结束时立即返回，不等待输入；没有更多输入时返回 errCanceled。
func readLine(ctx context.Context, in io.Reader) (string, error) {
	answer := make(chan string, 1)
	go func() {
		line, _ := bufio.NewReader(in).ReadString('\n')
		answer <- line
	}()
	select {
	case <-ctx.Done():
	case line := <-answer:
		if strings.HasSuffix(line, "\n") {
			return strings.TrimSpace(line), nil
		}
		if line != "" {
			fmt.Println()
			return strings.TrimSpace(line), nil
		}
	}
	fmt.Println()
	return "", errCanceled
}

var errCanceled = errors.New("已取消")
