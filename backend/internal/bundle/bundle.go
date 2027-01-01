// Package bundle verifies and safely opens a panel-to-goboard-backup archive.
//
// The archive is untrusted input: every entry must be a regular file or
// directory, paths are confined to a mode-700 temporary directory, and every
// byte used by the importer is covered by SHA256SUMS.
package bundle

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

const (
	// MaxArchiveBytes bounds extraction so a malformed archive cannot fill the
	// disk. A real database dump below 100 GiB is far inside this limit.
	MaxArchiveBytes = int64(100) << 30
	maxArchiveFiles = 100000
)

// Manifest is the safe metadata stored by panel-to-goboard-backup.
type Manifest struct {
	BundleVersion string         `json:"bundle_version"`
	SourcePanel   string         `json:"source_panel"`
	ExportedAt    string         `json:"exported_at"`
	DBName        string         `json:"db_name"`
	AppURL        string         `json:"app_url"`
	RedisDB       int            `json:"redis_db"`
	RedisPrefixes []string       `json:"redis_prefixes"`
	SessionCount  int            `json:"session_count"`
	HasSettings   bool           `json:"has_settings"`
	HasSessions   bool           `json:"has_sessions"`
	TableCounts   map[string]int `json:"table_counts"`
	Warnings      []string       `json:"warnings"`
}

// Bundle is a verified, extracted migration bundle. Close removes the temporary
// directory, including when verification failed after extraction.
type Bundle struct {
	Dir          string
	BaseDir      string
	Manifest     Manifest
	DatabaseSQL  string
	SettingsJSON string
	SessionsJSON string
	EnvMetaJSON  string
	HasSettings  bool
	HasSessions  bool
}

// Open extracts archive, verifies every listed file and opens the manifest.
// Nothing in the archive is executed. A failed Open always removes its temporary
// directory before returning.
func Open(archivePath string) (*Bundle, error) {
	file, err := os.Open(archivePath)
	if err != nil {
		return nil, fmt.Errorf("打开 bundle 失败：%w", err)
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("bundle 不是普通文件")
	}
	gz, err := gzip.NewReader(file)
	if err != nil {
		return nil, fmt.Errorf("bundle 不是有效的 .tar.gz：%w", err)
	}
	defer gz.Close()

	base, err := os.MkdirTemp("", "goboard-import-*")
	if err != nil {
		return nil, err
	}
	_ = os.Chmod(base, 0o700)
	cleanup := func() { _ = os.RemoveAll(base) }

	total := int64(0)
	files := 0
	seen := map[string]bool{}
	reader := tar.NewReader(gz)
	for {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			cleanup()
			return nil, fmt.Errorf("读取 bundle 失败：%w", err)
		}
		name, skip, err := safeEntryName(header.Name)
		if err != nil {
			cleanup()
			return nil, err
		}
		if skip {
			continue
		}
		if seen[name] {
			cleanup()
			return nil, fmt.Errorf("bundle 中有重复文件：%s", name)
		}
		seen[name] = true
		target := filepath.Join(base, filepath.FromSlash(name))
		if header.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o700); err != nil {
				cleanup()
				return nil, err
			}
			continue
		}
		if !header.FileInfo().Mode().IsRegular() {
			cleanup()
			return nil, fmt.Errorf("bundle 只允许普通文件和目录：%s", name)
		}
		files++
		if files > maxArchiveFiles {
			cleanup()
			return nil, errors.New("bundle 包含的文件数量过多")
		}
		if header.Size < 0 || header.Size > MaxArchiveBytes-total {
			cleanup()
			return nil, errors.New("bundle 解压后体积过大")
		}
		total += header.Size
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			cleanup()
			return nil, err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			cleanup()
			return nil, err
		}
		copied, copyErr := io.Copy(out, io.LimitReader(reader, header.Size))
		closeErr := out.Close()
		if copyErr != nil || closeErr != nil || copied != header.Size {
			cleanup()
			if copyErr != nil {
				return nil, copyErr
			}
			if closeErr != nil {
				return nil, closeErr
			}
			return nil, fmt.Errorf("bundle 文件长度不一致：%s", name)
		}
	}

	root, err := bundleRoot(base)
	if err != nil {
		cleanup()
		return nil, err
	}
	b := &Bundle{
		Dir: root, BaseDir: base,
		DatabaseSQL:  filepath.Join(root, "database.sql.gz"),
		SettingsJSON: filepath.Join(root, "settings.json"),
		SessionsJSON: filepath.Join(root, "sessions.json"),
		EnvMetaJSON:  filepath.Join(root, "env_meta.json"),
	}
	if err := b.verify(); err != nil {
		cleanup()
		return nil, err
	}
	if err := b.loadManifest(); err != nil {
		cleanup()
		return nil, err
	}
	return b, nil
}

func safeEntryName(raw string) (string, bool, error) {
	name := strings.TrimPrefix(raw, "./")
	if name == "" || name == "." {
		return "", true, nil
	}
	if strings.ContainsRune(name, '\\') {
		return "", false, fmt.Errorf("bundle 路径包含反斜杠：%s", raw)
	}
	clean := path.Clean(name)
	if clean == ".." || strings.HasPrefix(clean, "../") || strings.HasPrefix(clean, "/") {
		return "", false, fmt.Errorf("bundle 路径越界：%s", raw)
	}
	return clean, false, nil
}

// bundleRoot supports both files at the archive root and one wrapper directory
// (for example `panel-export/manifest.json`).
func bundleRoot(base string) (string, error) {
	if isFile(filepath.Join(base, "manifest.json")) {
		return base, nil
	}
	entries, err := os.ReadDir(base)
	if err != nil {
		return "", err
	}
	var dirs []string
	for _, entry := range entries {
		if entry.IsDir() {
			dirs = append(dirs, entry.Name())
		}
	}
	if len(dirs) == 1 && len(entries) == 1 && isFile(filepath.Join(base, dirs[0], "manifest.json")) {
		return filepath.Join(base, dirs[0]), nil
	}
	return "", errors.New("bundle 根目录缺少 manifest.json")
}

func isFile(name string) bool {
	info, err := os.Stat(name)
	return err == nil && info.Mode().IsRegular()
}

// verify checks SHA256SUMS and rejects unlisted files. It deliberately runs
// before manifest.json is parsed.
func (b *Bundle) verify() error {
	checksums, err := readChecksums(filepath.Join(b.Dir, "SHA256SUMS"))
	if err != nil {
		return err
	}
	listed := map[string]bool{}
	for name, want := range checksums {
		listed[name] = true
		full := filepath.Join(b.Dir, filepath.FromSlash(name))
		info, err := os.Lstat(full)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return fmt.Errorf("SHA256SUMS 列出的文件不存在：%s", name)
			}
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("SHA256SUMS 中的条目不是普通文件：%s", name)
		}
		got, err := hashFile(full)
		if err != nil {
			return err
		}
		if !strings.EqualFold(got, want) {
			return fmt.Errorf("SHA256 校验失败：%s", name)
		}
	}
	err = filepath.WalkDir(b.Dir, func(name string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(b.Dir, name)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if rel == "SHA256SUMS" {
			return nil
		}
		if !entry.Type().IsRegular() {
			return fmt.Errorf("bundle 中含不支持的文件类型：%s", rel)
		}
		if !listed[rel] {
			return fmt.Errorf("bundle 中有未列入 SHA256SUMS 的文件：%s", rel)
		}
		return nil
	})
	return err
}

func readChecksums(path string) (map[string]string, error) {
	file, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, errors.New("bundle 缺少 SHA256SUMS")
		}
		return nil, err
	}
	defer file.Close()
	out := map[string]string{}
	reader := newLineReader(file)
	for {
		line, err := reader()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		hash, name, ok := strings.Cut(line, " ")
		if !ok {
			return nil, fmt.Errorf("SHA256SUMS 行格式不正确：%q", line)
		}
		name = strings.TrimPrefix(strings.TrimSpace(name), "*")
		if len(hash) != sha256.Size*2 {
			return nil, fmt.Errorf("SHA256SUMS 校验值长度不正确：%s", hash)
		}
		if _, err := hex.DecodeString(hash); err != nil {
			return nil, fmt.Errorf("SHA256SUMS 校验值不是十六进制：%s", hash)
		}
		clean, skip, err := safeEntryName(name)
		if err != nil {
			return nil, err
		}
		if skip || clean == "SHA256SUMS" {
			return nil, fmt.Errorf("SHA256SUMS 不能列出自身：%s", name)
		}
		if _, exists := out[clean]; exists {
			return nil, fmt.Errorf("SHA256SUMS 重复列出：%s", clean)
		}
		out[clean] = strings.ToLower(hash)
	}
	if len(out) == 0 {
		return nil, errors.New("SHA256SUMS 为空")
	}
	return out, nil
}

func newLineReader(r io.Reader) func() (string, error) {
	buf := make([]byte, 0, 128)
	one := make([]byte, 1)
	return func() (string, error) {
		buf = buf[:0]
		for {
			n, err := r.Read(one)
			if n > 0 {
				if one[0] == '\n' {
					return string(buf), nil
				}
				if one[0] != '\r' {
					buf = append(buf, one[0])
				}
			}
			if err != nil {
				if errors.Is(err, io.EOF) && len(buf) > 0 {
					return string(buf), nil
				}
				return "", err
			}
		}
	}
}

func hashFile(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func (b *Bundle) loadManifest() error {
	if !isFile(filepath.Join(b.Dir, "database.sql.gz")) {
		return errors.New("bundle 缺少 database.sql.gz")
	}
	raw, err := os.ReadFile(filepath.Join(b.Dir, "manifest.json"))
	if err != nil {
		return err
	}
	if err := json.Unmarshal(raw, &b.Manifest); err != nil {
		return fmt.Errorf("manifest.json 格式不正确：%w", err)
	}
	if b.Manifest.BundleVersion == "" || !strings.HasPrefix(b.Manifest.BundleVersion, "1.") {
		return fmt.Errorf("不支持的 bundle_version：%s", b.Manifest.BundleVersion)
	}
	switch b.Manifest.SourcePanel {
	case "v2board", "v3board", "xboard":
	default:
		return fmt.Errorf("manifest.source_panel 不支持：%s", b.Manifest.SourcePanel)
	}
	if strings.TrimSpace(b.Manifest.DBName) == "" {
		return errors.New("manifest.db_name 为空")
	}
	b.HasSettings = isFile(b.SettingsJSON)
	b.HasSessions = isFile(b.SessionsJSON)
	if b.Manifest.HasSettings != b.HasSettings {
		return errors.New("manifest.has_settings 与 settings.json 不一致")
	}
	if b.Manifest.HasSessions != b.HasSessions {
		return errors.New("manifest.has_sessions 与 sessions.json 不一致")
	}
	if b.Manifest.HasSessions {
		if _, err := os.Stat(b.SessionsJSON); err != nil {
			return err
		}
	}
	return nil
}

// Close removes the extraction directory.
func (b *Bundle) Close() error {
	if b == nil || b.BaseDir == "" {
		return nil
	}
	return os.RemoveAll(b.BaseDir)
}
