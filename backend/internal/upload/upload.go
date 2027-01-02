// Package upload 保存和提供管理员上传的站点图标等小图片。
package upload

import (
	"bytes"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	// MaxLogoBytes 是单张 Logo 的最大字节数。
	MaxLogoBytes = 2 << 20
	// MaxLogoRequestBytes 为 multipart 边界和表单字段预留空间。
	MaxLogoRequestBytes = MaxLogoBytes + 1<<20
)

var (
	// ErrLogoTooLarge 表示文件超过 2 MB。
	ErrLogoTooLarge = errors.New("logo too large")
	// ErrLogoInvalid 表示扩展名、MIME 或图片结构不正确。
	ErrLogoInvalid = errors.New("logo invalid")
)

var logoNamePattern = regexp.MustCompile(`^logo_[0-9a-f]{64}\.(png|jpg|webp|ico)$`)

var extensions = map[string]string{
	".png":  "png",
	".jpg":  "jpg",
	".jpeg": "jpg",
	".webp": "webp",
	".ico":  "ico",
}

var contentTypes = map[string]string{
	"png":  "image/png",
	"jpg":  "image/jpeg",
	"webp": "image/webp",
	"ico":  "image/x-icon",
}

// Store 使用固定目录保存上传文件。文件名由随机字节生成，不包含用户输入。
type Store struct {
	dir string
}

// New 创建文件存储。目录可以尚不存在，首次上传时创建。
func New(dir string) (*Store, error) {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return nil, errors.New("上传目录不能为空")
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("解析上传目录失败：%w", err)
	}
	return &Store{dir: abs}, nil
}

// Dir 返回实际使用的绝对上传目录，用于启动诊断和错误日志。
func (s *Store) Dir() string { return s.dir }

// EnsureDir 创建上传目录。权限不足或路径不是目录时返回带有目录路径的错误。
func (s *Store) EnsureDir() error {
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return fmt.Errorf("创建上传目录 %s 失败：%w", s.dir, err)
	}
	return nil
}

// SaveLogo 校验并保存图片，返回可直接用于设置项的 /uploads/ 路径。
func (s *Store) SaveLogo(filename string, r io.Reader) (string, error) {
	ext := strings.ToLower(filepath.Ext(filepath.Base(filename)))
	format, ok := extensions[ext]
	if !ok {
		return "", ErrLogoInvalid
	}
	data, err := io.ReadAll(io.LimitReader(r, MaxLogoBytes+1))
	if err != nil {
		return "", fmt.Errorf("读取上传文件失败：%w", err)
	}
	if len(data) == 0 {
		return "", ErrLogoInvalid
	}
	if len(data) > MaxLogoBytes {
		return "", ErrLogoTooLarge
	}
	detected, err := validateImage(data, format)
	if err != nil {
		return "", err
	}
	if detected != format {
		return "", ErrLogoInvalid
	}
	var random [32]byte
	if _, err := rand.Read(random[:]); err != nil {
		return "", fmt.Errorf("生成上传文件名失败：%w", err)
	}
	name := "logo_" + hex.EncodeToString(random[:]) + "." + format
	if err := s.EnsureDir(); err != nil {
		return "", err
	}
	path := filepath.Join(s.dir, name)
	file, err := os.CreateTemp(s.dir, ".logo-*")
	if err != nil {
		return "", fmt.Errorf("创建上传文件失败：%w", err)
	}
	temp := file.Name()
	defer os.Remove(temp)
	if _, err := file.Write(data); err != nil {
		_ = file.Close()
		return "", fmt.Errorf("写入上传文件失败：%w", err)
	}
	if err := file.Chmod(0o644); err != nil {
		_ = file.Close()
		return "", fmt.Errorf("设置上传文件权限失败：%w", err)
	}
	if err := file.Close(); err != nil {
		return "", fmt.Errorf("关闭上传文件失败：%w", err)
	}
	if err := os.Rename(temp, path); err != nil {
		return "", fmt.Errorf("保存上传文件失败：%w", err)
	}
	return "/uploads/" + name, nil
}

// validateImage 按实际内容识别格式并做基本结构检查，不信任上传文件的后缀。
func validateImage(data []byte, format string) (string, error) {
	if len(data) == 0 {
		return "", ErrLogoInvalid
	}
	mimeType := http.DetectContentType(data)
	detected := ""
	switch mimeType {
	case "image/png":
		detected = "png"
	case "image/jpeg":
		detected = "jpg"
	case "image/webp":
		detected = "webp"
	case "image/x-icon", "image/vnd.microsoft.icon":
		detected = "ico"
	default:
		return "", ErrLogoInvalid
	}
	if detected != format {
		return "", ErrLogoInvalid
	}
	switch format {
	case "png", "jpg":
		cfg, actual, err := image.DecodeConfig(bytes.NewReader(data))
		want := format
		if want == "jpg" {
			want = "jpeg"
		}
		if err != nil || actual != want || cfg.Width <= 0 || cfg.Height <= 0 {
			return "", ErrLogoInvalid
		}
	case "webp":
		if !validWebP(data) {
			return "", ErrLogoInvalid
		}
	case "ico":
		if !validICO(data) {
			return "", ErrLogoInvalid
		}
	default:
		return "", ErrLogoInvalid
	}
	return detected, nil
}

// validWebP 检查 RIFF 长度和首个 WebP 块，防止仅伪造文件头。
func validWebP(data []byte) bool {
	if len(data) < 20 || !bytes.Equal(data[:4], []byte("RIFF")) || !bytes.Equal(data[8:12], []byte("WEBP")) {
		return false
	}
	size := uint64(binary.LittleEndian.Uint32(data[4:8])) + 8
	if size != uint64(len(data)) {
		return false
	}
	switch string(data[12:16]) {
	case "VP8 ", "VP8L", "VP8X":
	default:
		return false
	}
	chunk := uint64(binary.LittleEndian.Uint32(data[16:20]))
	return chunk <= uint64(len(data)-20)
}

// validICO 检查目录项数量和每个图片数据是否落在文件范围内。
func validICO(data []byte) bool {
	if len(data) < 22 || !bytes.Equal(data[:4], []byte{0, 0, 1, 0}) {
		return false
	}
	count := int(binary.LittleEndian.Uint16(data[4:6]))
	if count == 0 || count > 256 || len(data) < 6+count*16 {
		return false
	}
	for i := range count {
		entry := 6 + i*16
		size := uint64(binary.LittleEndian.Uint32(data[entry+8 : entry+12]))
		offset := uint64(binary.LittleEndian.Uint32(data[entry+12 : entry+16]))
		if size == 0 || offset < uint64(6+count*16) || offset+size > uint64(len(data)) {
			return false
		}
	}
	return true
}

// LogoName 从 /uploads/ 地址中取出安全的文件名。外部地址返回 false。
func LogoName(url string) (string, bool) {
	if !strings.HasPrefix(url, "/uploads/") {
		return "", false
	}
	name := strings.TrimPrefix(url, "/uploads/")
	if !logoNamePattern.MatchString(name) {
		return "", false
	}
	return name, true
}

// IsLogoURL 判断是否为上传后保存到站内的 Logo 地址。
func IsLogoURL(url string) bool {
	_, ok := LogoName(url)
	return ok
}

// RemoveLogoURL 删除仍指向本地上传目录的旧 Logo，外部地址不处理。
func (s *Store) RemoveLogoURL(url string) error {
	name, ok := LogoName(url)
	if !ok {
		return nil
	}
	err := os.Remove(filepath.Join(s.dir, name))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

// ServeHTTP 只提供符合 logo 命名规则的文件，防止目录遍历和列出目录。
func (s *Store) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
		return
	}
	name, ok := LogoName(r.URL.Path)
	if !ok {
		http.NotFound(w, r)
		return
	}
	path := filepath.Join(s.dir, name)
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	file, err := os.Open(path)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer file.Close()
	format := strings.TrimPrefix(filepath.Ext(name), ".")
	w.Header().Set("Content-Type", contentTypes[format])
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	http.ServeContent(w, r, name, info.ModTime(), file)
}
