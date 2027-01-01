package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"goboard/internal/config"
	"goboard/internal/service"
	"goboard/internal/store"
)

type backupSettingsOptions struct {
	show           bool
	schedule       string
	intervalHours  int
	weekday        int
	cron           string
	time           string
	keep           int
	uploadEnabled  bool
	endpoint       string
	region         string
	bucket         string
	prefix         string
	accessKey      string
	secretKey      string
	secretKeyStdin bool
	set            map[string]bool
}

func bindBackupSettingsFlags(fs *flag.FlagSet, o *backupSettingsOptions) {
	fs.BoolVar(&o.show, "show", false, "只显示当前备份设置")
	fs.StringVar(&o.schedule, "schedule", "", "自动备份频率: hours|daily|weekly|cron，默认沿用当前设置")
	fs.IntVar(&o.intervalHours, "interval-hours", 1, "hours 模式的间隔小时数（1-23）")
	fs.IntVar(&o.intervalHours, "every-hours", 1, "同 --interval-hours")
	fs.IntVar(&o.weekday, "weekday", 0, "weekly 模式的星期（0=周日，1=周一，…，6=周六）")
	fs.StringVar(&o.cron, "cron", "", "cron 模式的 5 段表达式，如 \"0 3 * * *\"")
	fs.StringVar(&o.time, "time", "03:30", "daily/weekly 模式的备份时间 HH:MM")
	fs.IntVar(&o.keep, "keep", 7, "本地保留的备份份数")
	fs.BoolVar(&o.uploadEnabled, "upload-enabled", false, "上传到 S3 兼容的对象存储")
	fs.StringVar(&o.endpoint, "endpoint", "", "对象存储地址，如 https://s3.example.com")
	fs.StringVar(&o.region, "region", "", "对象存储区域，留空自动查询")
	fs.StringVar(&o.bucket, "bucket", "", "对象存储桶")
	fs.StringVar(&o.prefix, "prefix", "", "对象存储中的目录")
	fs.StringVar(&o.accessKey, "access-key", "", "对象存储访问密钥 ID")
	fs.StringVar(&o.secretKey, "secret-key", "", "对象存储密钥（不建议放在命令行历史中）")
	fs.BoolVar(&o.secretKeyStdin, "secret-key-stdin", false, "从标准输入读取对象存储密钥")
}

func runBackupSettings(o *backupSettingsOptions, fs *flag.FlagSet) error {
	fs.Visit(func(f *flag.Flag) { o.set[f.Name] = true })
	update := false
	for _, name := range []string{"schedule", "interval-hours", "every-hours", "weekday", "cron", "time", "keep", "upload-enabled", "endpoint", "region", "bucket", "prefix", "access-key", "secret-key", "secret-key-stdin"} {
		if o.set[name] {
			update = true
		}
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	s, err := store.Connect(cfg.MySQL, cfg.MaxDBConns)
	if err != nil {
		return err
	}
	defer s.DB.Close()
	ctx, stop := interruptible()
	defer stop()
	settings, err := service.NewSettingsStore(ctx, s)
	if err != nil {
		return err
	}
	if update {
		raw := map[string]any{}
		schedule := strings.ToLower(strings.TrimSpace(o.schedule))
		// 只设置间隔、星期或 Cron 时，自动切换到对应的频率。
		if schedule == "" {
			switch {
			case o.set["interval-hours"] || o.set["every-hours"]:
				schedule = service.BackupScheduleHours
			case o.set["weekday"]:
				schedule = service.BackupScheduleWeekly
			case o.set["cron"]:
				schedule = service.BackupScheduleCron
			}
		}
		if schedule != "" {
			raw["schedule"] = schedule
		}
		if o.set["interval-hours"] || o.set["every-hours"] {
			raw["interval_hours"] = o.intervalHours
		}
		if o.set["weekday"] {
			raw["weekday"] = o.weekday
		}
		if o.set["cron"] {
			raw["cron"] = o.cron
		}
		if o.set["time"] {
			raw["time"] = o.time
		}
		if o.set["keep"] {
			raw["keep"] = o.keep
		}
		if o.set["upload-enabled"] {
			raw["upload_enabled"] = o.uploadEnabled
		}
		if o.set["endpoint"] {
			raw["endpoint"] = o.endpoint
		}
		if o.set["region"] {
			raw["region"] = o.region
		}
		if o.set["bucket"] {
			raw["bucket"] = o.bucket
		}
		if o.set["prefix"] {
			raw["prefix"] = o.prefix
		}
		if o.set["access-key"] {
			raw["access_key"] = o.accessKey
		}
		if o.set["secret-key"] {
			raw["secret_key"] = o.secretKey
		}
		if o.set["secret-key-stdin"] {
			line, err := bufio.NewReader(os.Stdin).ReadString('\n')
			if err != nil && !errors.Is(err, io.EOF) {
				return err
			}
			raw["secret_key"] = strings.TrimRight(line, "\r\n")
		}
		body, err := json.Marshal(raw)
		if err != nil {
			return err
		}
		if err := settings.Update(ctx, "backup", body); err != nil {
			return err
		}
	}
	current := settings.Get().Backup
	body, err := json.MarshalIndent(current, "", "  ")
	if err != nil {
		return err
	}
	fmt.Println(string(body))
	return nil
}

type restoreOptions struct {
	file      string
	confirmed bool
}

func runRestore(o *restoreOptions) error {
	if !o.confirmed {
		return errors.New("恢复会替换整个数据库，请确认已停止服务并加 --yes")
	}
	if o.file == "" {
		return errors.New("请用 --file 指定备份文件")
	}
	if !filepath.IsAbs(o.file) {
		abs, err := filepath.Abs(o.file)
		if err != nil {
			return err
		}
		o.file = abs
	}
	info, err := os.Stat(o.file)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New("备份文件不是普通文件")
	}
	if err := stopRequired(); err != nil {
		return err
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	s, err := store.Connect(cfg.MySQL, cfg.MaxDBConns)
	if err != nil {
		return err
	}
	defer s.DB.Close()
	settings, err := service.NewSettingsStore(context.Background(), s)
	if err != nil {
		return err
	}
	ctx, stop := interruptible()
	defer stop()
	backups := service.NewBackups(settings)
	backups.Configure(backupConfig(cfg))
	if err := backups.CheckUser(os.Geteuid()); err != nil {
		return err
	}
	// Copy the target before creating the mandatory pre-restore backup: pruning
	// after the new backup must not remove the file being restored.
	suffix := ".sql"
	if strings.HasSuffix(strings.ToLower(o.file), ".gz") {
		suffix = ".sql.gz"
	}
	tmp, err := os.CreateTemp("", "goboard-restore-*"+suffix)
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	source, err := os.Open(o.file)
	if err != nil {
		tmp.Close()
		return err
	}
	_, copyErr := io.Copy(tmp, source)
	source.Close()
	closeErr := tmp.Close()
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	fmt.Println("正在创建恢复前备份...")
	pre, err := backups.Create(ctx)
	if err != nil {
		return fmt.Errorf("恢复前备份失败，未执行恢复：%w", err)
	}
	fmt.Printf("恢复前备份：%s\n", backups.Path(pre.Name))
	fmt.Println("正在恢复数据库，服务需要保持停止状态...")
	if err := backups.Restore(ctx, tmpName); err != nil {
		return err
	}
	fmt.Println("数据库已恢复。请启动服务，启动时会执行必要的迁移。")
	return nil
}

// stopRequired refuses to restore while the installed service is active. The
// installer also stops it before invoking this command.
func stopRequired() error {
	path, err := exec.LookPath("systemctl")
	if err != nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "is-active", "--quiet", "goboard")
	if err := cmd.Run(); err == nil {
		return errors.New("请先停止 goboard 服务：systemctl stop goboard")
	}
	return nil
}
