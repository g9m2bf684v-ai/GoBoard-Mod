package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/joho/godotenv"

	"goboard/internal/api"
	"goboard/internal/compat"
	"goboard/internal/config"
	"goboard/internal/httpx"
	"goboard/internal/store"
)

// Version 是发布的版本，编译时写入
var Version = "dev"

const usage = `用法：
  goboard                         启动服务
  goboard create-admin <邮箱>     创建管理员，或重置已有账号的密码并设为管理员
  goboard backup                  立即备份数据库
  goboard backup-settings [参数]  查看或修改自动备份频率（每小时/每天/每周/Cron）和 S3 上传
  goboard restore --file <文件> --yes
                                  先备份当前数据库，再用 .sql.gz 备份覆盖数据库（需先停止服务）
  goboard clear-users [--days 30] [--yes]
                                  删除注册超过指定天数、从未登录，且没有套餐、流量、余额、订单和其他记录的用户，--yes 跳过确认
  goboard reset-subscriptions [--after ID]
                                  更换全部用户的订阅地址和 UUID，--after 只处理 ID 更大的用户，用于中断后继续
  goboard import [--from 旧面板的数据库 | --bundle 文件.tar.gz | --sql 文件.sql[.gz]]
                 [--sessions-json sessions.json] [--redis-addr host:port]
                 [--redis-db 1] [--redis-prefix 前缀] [--redis-password 密码]
                 [--settings-json settings.json] [--v3board-env .env]
                 [--allow-duplicate-email error|skip|rename] [--unmapped-out 文件]
                 [--skip-sessions] [--yes] [--dry-run]
                                  从 Xboard/V2Board/V3Board/Xboard 导入数据，先显示检查结果，确认后导入。
                                  --bundle 自动解压、校验 SHA256SUMS、证明来源并导入 bundle
                                  --sql 把 SQL dump 载入临时库再导入；--from 是 SQLite/MySQL DSN
                                  --sessions-json 或 --redis-* 把旧登录会话写入 GoBoard session 表
                                  --v3board-env 从 V3Board .env 推导 compat Redis 配置和会话来源
                                  --dry-run 只读检查；--yes 跳过确认
                                  --redis-password 建议改用 GOBOARD_IMPORT_REDIS_PASSWORD
                                  --skip-sessions 不导入会话，继续使用 Redis fallback
  goboard admin-path              查看后台路径
  goboard reset-admin-path        重新生成后台路径，并取消后台域名和“只允许通过用户端网址访问”
  goboard version                 查看版本`

func main() {
	if err := run(os.Args[1:]); err != nil {
		slog.Error("服务异常退出", "err", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 1 && args[0] == "version" {
		fmt.Println(Version)
		return nil
	}
	if len(args) > 0 {
		if err := loadInstalledConfig(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
	if command := maintenanceCommand(args); command != nil {
		if err := command(); err != nil {
			fmt.Fprintln(os.Stderr, httpx.Text(err))
			os.Exit(1)
		}
		return nil
	}
	command := strings.Join(args[:min(len(args), 1)], "")
	arity, known := map[string]int{"": 0, "create-admin": 2, "admin-path": 1, "reset-admin-path": 1}[command]
	if !known || len(args) != arity {
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	// 只有 compat.legacy_sessions 开启时才连接 v3board 的 Redis，且只读。
	// 连接失败只警告，不阻止启动，也不影响 GoBoard 的原生 JWT 登录。
	sessions, err := compat.OpenStore(ctx, cfg.Compat, cfg.Redis)
	if err != nil {
		slog.Warn("无法连接原项目会话 Redis，将只使用 GoBoard 中已导入的旧版会话", "err", err)
	} else if sessions != nil {
		defer sessions.Close()
		slog.Info("已启用旧版登录会话兼容", "redis_db", cfg.Compat.LegacySessionDB)
	}
	s, err := store.Open(ctx, cfg.MySQL, cfg.MaxDBConns)
	if err != nil {
		return err
	}
	defer s.DB.Close()
	app, err := api.NewWithOptions(ctx, s, cfg.JWTSecret, cfg.TrustedProxies, cfg.ThemeDir, api.Options{Compat: cfg.Compat, Sessions: sessions, UploadDir: cfg.UploadDir})
	if err != nil {
		return err
	}

	switch command {
	case "create-admin":
		password, err := app.Accounts.CreateAdmin(ctx, args[1])
		if err != nil {
			return err
		}
		fmt.Println("密码：" + password)
		return nil
	case "admin-path":
		if path := app.Settings.Get().Safe.AdminPath; path != "" {
			fmt.Println("/" + path + "/")
			if host := app.Settings.Get().Safe.AdminHost; host != "" {
				fmt.Println("只能通过后台域名打开：" + host)
			}
		} else {
			fmt.Println("还没有后台路径，设置 GOBOARD_WEB_DIR 后启动服务时生成")
		}
		return nil
	case "reset-admin-path":
		if err := app.Settings.ResetAdminAccess(ctx); err != nil {
			return err
		}
		fmt.Println("/" + app.Settings.Get().Safe.AdminPath + "/")
		fmt.Println("重启服务后生效")
		return nil
	}

	if cfg.WebDir != "" {
		if err := app.ServePages(ctx, cfg.WebDir); err != nil {
			return err
		}
	}
	app.System.Version = Version
	app.Backups.Configure(backupConfig(cfg))
	app.TrafficQueue.Configure(cfg.AMQPURL, "goboard.traffic")
	return serve(ctx, cfg.Listen, app)
}

// installedConfig 是安装脚本写入的配置，服务由 systemd 读取它。
const installedConfig = "/etc/goboard/goboard.env"

// loadInstalledConfig 使命令可以直接执行，不用先读取配置。已设置环境变量或没有该文件时不处理。
func loadInstalledConfig() error {
	if os.Getenv("GOBOARD_DSN") != "" {
		return nil
	}
	if err := godotenv.Load(installedConfig); err != nil && !errors.Is(err, fs.ErrNotExist) {
		if errors.Is(err, fs.ErrPermission) {
			return errors.New("没有权限读取 " + installedConfig + "，请用 root 执行")
		}
		// 解析错误中可能含有密码，不显示
		return errors.New(installedConfig + " 的格式不正确")
	}
	return nil
}

func serve(ctx context.Context, listen string, app *api.App) error {
	srv := &http.Server{
		Addr:              listen,
		Handler:           app.Handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    16 << 10,
	}

	var background sync.WaitGroup
	defer background.Wait()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	background.Go(func() { app.Run(ctx) })

	failed := make(chan error, 1)
	go func() {
		slog.Info("服务已启动", "version", Version, "listen", listen)
		failed <- srv.ListenAndServe()
	}()
	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}
	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelShutdown()
	return srv.Shutdown(shutdownCtx)
}
