package service

import (
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"
)

// Restore replaces the database contents from a gzip-compressed mysqldump file.
// The caller must stop the GoBoard service and create a pre-restore backup first;
// cmd/goboard restore does both. The SQL file must be produced by this program's
// backup command (or an equivalent mysqldump of the same database).
func (b *Backups) Restore(ctx context.Context, file string) error {
	source, err := os.Open(file)
	if err != nil {
		return err
	}
	defer source.Close()
	var input io.Reader = source
	if strings.HasSuffix(strings.ToLower(file), ".gz") {
		gzipReader, err := gzip.NewReader(source)
		if err != nil {
			return err
		}
		defer gzipReader.Close()
		input = gzipReader
	}
	program := b.config.RestoreProgram
	if program == "" {
		program = "mysql"
	}
	path, err := exec.LookPath(program)
	if err != nil {
		return fmt.Errorf("找不到 mysql 客户端 %s", program)
	}
	options, err := b.options()
	if err != nil {
		return err
	}
	defer options.Close()
	cmd := exec.CommandContext(ctx, path, "--defaults-file=/dev/fd/3",
		"--default-character-set=utf8mb4", b.config.MySQL.DBName)
	cmd.ExtraFiles = []*os.File{options}
	cmd.Stdin = input
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	cmd.WaitDelay = 10 * time.Second
	if err := cmd.Run(); err != nil {
		detail := strings.TrimSpace(stderr.String())
		if detail == "" {
			detail = err.Error()
		}
		return fmt.Errorf("恢复数据库失败：%s", truncateRunes(detail, maxBackupDetail))
	}
	return nil
}
