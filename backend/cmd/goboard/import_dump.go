package main

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"

	"goboard/internal/config"
	"goboard/internal/store"
)

// tempImportDB is a disposable MySQL database used to read database.sql.gz or a
// loose legacy .sql dump without touching the GoBoard schema. It is created and
// dropped with credentials that have CREATE/DROP privileges; by default that is
// GOBOARD_DSN, optionally overridden by GOBOARD_IMPORT_ADMIN_DSN.
type tempImportDB struct {
	name      string
	dsn       string
	admin     *mysql.Config
	dropAfter bool
}

func createTempImportDB(ctx context.Context, cfg *config.Config) (*tempImportDB, error) {
	admin, err := importAdminConfig(cfg)
	if err != nil {
		return nil, err
	}
	s, err := store.Connect(admin, 2)
	if err != nil {
		return nil, err
	}
	defer s.DB.Close()
	if err := s.DB.PingContext(ctx); err != nil {
		return nil, errors.New("无法连接用于创建临时导入库的 MySQL")
	}
	name, err := tempImportDatabaseName()
	if err != nil {
		return nil, err
	}
	if _, err := s.DB.ExecContext(ctx, "CREATE DATABASE `"+name+"` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci"); err != nil {
		return nil, fmt.Errorf("无法创建临时导入库 %s（需要 CREATE/DROP 权限；可设置 GOBOARD_IMPORT_ADMIN_DSN）：%w", name, err)
	}
	source := admin.Clone()
	source.DBName = name
	source.ParseTime = true
	source.Loc = time.UTC
	return &tempImportDB{name: name, dsn: source.FormatDSN(), admin: admin, dropAfter: true}, nil
}

func importAdminConfig(cfg *config.Config) (*mysql.Config, error) {
	if raw := strings.TrimSpace(os.Getenv("GOBOARD_IMPORT_ADMIN_DSN")); raw != "" {
		admin, err := mysql.ParseDSN(raw)
		if err != nil {
			return nil, errors.New("GOBOARD_IMPORT_ADMIN_DSN 不正确")
		}
		admin.ParseTime = true
		admin.Loc = time.UTC
		return admin, nil
	}
	if cfg == nil || cfg.MySQL == nil {
		return nil, errors.New("缺少 MySQL 连接配置")
	}
	return cfg.MySQL.Clone(), nil
}

func tempImportDatabaseName() (string, error) {
	random := make([]byte, 6)
	if _, err := rand.Read(random); err != nil {
		return "", err
	}
	return "goboard_import_" + time.Now().UTC().Format("20060102_150405") + "_" + hex.EncodeToString(random), nil
}

// loadSQL loads a .sql or .sql.gz dump into the temporary database using the
// MySQL client. The password goes into a mode-600 option file and is never put
// on the command line or into the environment.
func (t *tempImportDB) loadSQL(ctx context.Context, cfg *config.Config, file string) error {
	client := ""
	if cfg != nil {
		client = cfg.MySQLClient
	}
	if client == "" {
		client = "mysql"
	}
	program, err := exec.LookPath(client)
	if err != nil {
		return fmt.Errorf("找不到 MySQL 客户端 %s", client)
	}
	input, err := os.Open(file)
	if err != nil {
		return err
	}
	defer input.Close()
	var reader io.Reader = input
	if strings.HasSuffix(strings.ToLower(file), ".gz") {
		gz, err := gzip.NewReader(input)
		if err != nil {
			return fmt.Errorf("SQL 文件不是有效的 gzip：%w", err)
		}
		defer gz.Close()
		reader = gz
	}
	reader = stripDefinerClauses(reader)
	options, cleanup, err := tempMySQLOptionsFile(t.admin)
	if err != nil {
		return err
	}
	defer cleanup()
	cmd := exec.CommandContext(ctx, program, "--defaults-extra-file="+options,
		"--default-character-set=utf8mb4", "--one-database", t.name)
	cmd.Stdin = reader
	cmd.Stdout = io.Discard
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	cmd.Env = []string{"PATH=" + os.Getenv("PATH")}
	cmd.WaitDelay = 10 * time.Second
	if err := cmd.Run(); err != nil {
		detail := strings.TrimSpace(stderr.String())
		if detail == "" {
			detail = err.Error()
		}
		return fmt.Errorf("导入 SQL dump 失败：%s", truncateText(detail, 1000))
	}
	return nil
}

// Definir clauses in a source dump refer to the old panel's MySQL account,
// which a GoBoard DB user is not allowed to assume (ERROR 1227). The legacy
// routines/triggers/views are only needed while the temporary source database
// is loaded, so strip the clause on DDL lines and let MySQL attach the current
// temporary-import user as definer. INSERT data is never rewritten.
var definerPattern = regexp.MustCompile("DEFINER=`[^`]*`@`[^`]*`[ \\t]*")

type definerStrippingReader struct {
	reader  *bufio.Reader
	pending []byte
	err     error
}

func stripDefinerClauses(input io.Reader) io.Reader {
	return &definerStrippingReader{reader: bufio.NewReaderSize(input, 64*1024)}
}

func (r *definerStrippingReader) Read(p []byte) (int, error) {
	for len(r.pending) == 0 {
		if r.err != nil {
			return 0, r.err
		}
		line, err := r.reader.ReadBytes('\n')
		if len(line) > 0 {
			r.pending = stripDefinerLine(line)
		}
		if err != nil {
			r.err = err
		}
	}
	n := copy(p, r.pending)
	r.pending = r.pending[n:]
	return n, nil
}

func stripDefinerLine(line []byte) []byte {
	trimmed := bytes.TrimLeft(line, " \t\r")
	if !bytes.HasPrefix(trimmed, []byte("CREATE ")) &&
		!bytes.HasPrefix(trimmed, []byte("ALTER ")) &&
		!bytes.HasPrefix(trimmed, []byte("/*!500")) {
		return line
	}
	if !bytes.Contains(line, []byte("DEFINER=")) {
		return line
	}
	return definerPattern.ReplaceAll(line, nil)
}

func tempMySQLOptionsFile(c *mysql.Config) (path string, cleanup func(), err error) {
	file, err := os.CreateTemp("", "goboard-import-my.cnf-*")
	if err != nil {
		return "", nil, err
	}
	path = file.Name()
	cleanup = func() {
		_ = file.Close()
		_ = os.Remove(path)
	}
	if err := file.Chmod(0o600); err != nil {
		cleanup()
		return "", nil, err
	}
	lines := []string{"[client]", "user=" + mysqlOptionValue(c.User), "password=" + mysqlOptionValue(c.Passwd), "get-server-public-key"}
	if c.Net == "unix" {
		lines = append(lines, "protocol=socket", "socket="+mysqlOptionValue(c.Addr))
	} else {
		host, port := c.Addr, "3306"
		if at := strings.LastIndexByte(c.Addr, ':'); at >= 0 {
			host, port = strings.Trim(c.Addr[:at], "[]"), c.Addr[at+1:]
		}
		lines = append(lines, "protocol=tcp", "host="+mysqlOptionValue(host), "port="+port)
	}
	switch c.TLSConfig {
	case "", "false", "preferred":
	case "skip-verify":
		lines = append(lines, "ssl-mode=REQUIRED")
	default:
		lines = append(lines, "ssl-mode=VERIFY_IDENTITY")
		for _, path := range []string{os.Getenv("SSL_CERT_FILE"), "/etc/ssl/certs/ca-certificates.crt", "/etc/pki/tls/certs/ca-bundle.crt", "/etc/ssl/cert.pem"} {
			if path != "" {
				if _, err := os.Stat(path); err == nil {
					lines = append(lines, "ssl-ca="+mysqlOptionValue(path))
					break
				}
			}
		}
	}
	if _, err := io.WriteString(file, strings.Join(lines, "\n")+"\n"); err != nil {
		cleanup()
		return "", nil, err
	}
	if err := file.Close(); err != nil {
		cleanup()
		return "", nil, err
	}
	return path, cleanup, nil
}

func mysqlOptionValue(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`, "\r", `\r`, "\t", `\t`).Replace(s) + `"`
}

func truncateText(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	return s[:limit] + "…"
}

// drop removes the temporary database. It uses a fresh context so a cancelled
// import can still clean up. The caller only logs a failure.
func (t *tempImportDB) drop() error {
	if t == nil || !t.dropAfter || t.name == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	s, err := store.Connect(t.admin, 2)
	if err != nil {
		return err
	}
	defer s.DB.Close()
	_, err = s.DB.ExecContext(ctx, "DROP DATABASE IF EXISTS `"+t.name+"`")
	if err == nil {
		t.dropAfter = false
	}
	return err
}
