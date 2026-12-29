// Package legacytheme loads optional legacy Vue themes from a directory.
//
// A theme directory contains theme.json (the upstream Vue theme manifest) and
// index.html plus built assets. The React/TS site stays the default; this package
// only serves a theme when the administrator explicitly enables it.
package legacytheme

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const (
	ManifestFile = "theme.json"
	IndexFile    = "index.html"
	maxValueLen  = 64 << 10
)

var (
	themeIDPattern   = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,63}$`)
	fieldNamePattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)
)

// Field is one configurable field from theme.json.
type Field struct {
	Label         string            `json:"label"`
	Placeholder   string            `json:"placeholder,omitempty"`
	FieldName     string            `json:"field_name"`
	FieldType     string            `json:"field_type"`
	SelectOptions map[string]string `json:"select_options,omitempty"`
	DefaultValue  any               `json:"default_value,omitempty"`
}

type manifest struct {
	Name        string  `json:"name"`
	Description string  `json:"description"`
	Version     string  `json:"version"`
	Configs     []Field `json:"configs"`
}

// Theme is one loaded legacy theme.
type Theme struct {
	ID          string
	Name        string
	Description string
	Version     string
	Fields      []Field
	dir         string
}

// Manager holds the loaded themes. The theme directory is scanned only at
// startup, so page requests never touch the filesystem for directory listing.
type Manager struct {
	dir    string
	order  []string
	themes map[string]*Theme
}

// New scans dir. A missing directory is not an error: legacy themes are optional.
func New(dir string) (*Manager, error) {
	m := &Manager{dir: dir, themes: map[string]*Theme{}}
	if strings.TrimSpace(dir) == "" {
		return m, nil
	}
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return m, nil
	}
	if err != nil {
		return nil, fmt.Errorf("读取旧主题目录失败：%w", err)
	}
	for _, entry := range entries {
		if !entry.IsDir() || entry.Type()&os.ModeSymlink != 0 {
			continue
		}
		id := entry.Name()
		if !themeIDPattern.MatchString(id) {
			continue
		}
		t, err := load(filepath.Join(dir, id), id)
		if err != nil {
			// A malformed optional theme must not stop the whole panel. The user
			// site falls back to the React/TS build when the selected theme is
			// unavailable.
			slog.Warn("跳过无效的旧主题", "theme", id, "err", err)
			continue
		}
		m.themes[id] = t
		m.order = append(m.order, id)
	}
	slices.Sort(m.order)
	return m, nil
}

func load(dir, id string) (*Theme, error) {
	base, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return nil, err
	}
	manifestPath, err := filepath.EvalSymlinks(filepath.Join(dir, ManifestFile))
	if err != nil {
		return nil, err
	}
	if !strings.HasPrefix(manifestPath, base+string(filepath.Separator)) {
		return nil, errors.New("theme.json 不在主题目录中")
	}
	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		return nil, err
	}
	var m manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("theme.json 无法解析：%w", err)
	}
	if len(m.Configs) > 100 {
		return nil, errors.New("配置项过多")
	}
	fields := make([]Field, 0, len(m.Configs))
	seen := map[string]bool{}
	for _, field := range m.Configs {
		if !fieldNamePattern.MatchString(field.FieldName) || seen[field.FieldName] {
			return nil, fmt.Errorf("配置项名称不正确：%q", field.FieldName)
		}
		seen[field.FieldName] = true
		switch field.FieldType {
		case "input", "textarea":
			if _, ok := field.DefaultValue.(string); field.DefaultValue != nil && !ok {
				return nil, fmt.Errorf("配置项 %s 的默认值应为文本", field.FieldName)
			}
		case "select":
			if len(field.SelectOptions) == 0 {
				return nil, fmt.Errorf("配置项 %s 缺少可选项", field.FieldName)
			}
			if v, ok := field.DefaultValue.(string); ok && v != "" {
				if _, exists := field.SelectOptions[v]; !exists {
					return nil, fmt.Errorf("配置项 %s 的默认值不在可选项中", field.FieldName)
				}
			}
		default:
			return nil, fmt.Errorf("配置项 %s 的类型不正确", field.FieldName)
		}
		fields = append(fields, field)
	}
	if strings.TrimSpace(m.Name) == "" {
		m.Name = id
	}
	indexPath, err := filepath.EvalSymlinks(filepath.Join(dir, IndexFile))
	if err != nil {
		return nil, fmt.Errorf("缺少 %s：%w", IndexFile, err)
	}
	if !strings.HasPrefix(indexPath, base+string(filepath.Separator)) {
		return nil, errors.New("index.html 不在主题目录中")
	}
	return &Theme{ID: id, Name: m.Name, Description: m.Description, Version: m.Version, Fields: fields, dir: dir}, nil
}

// List returns all themes in stable order.
func (m *Manager) List() []*Theme {
	out := make([]*Theme, 0, len(m.order))
	for _, id := range m.order {
		out = append(out, m.themes[id])
	}
	return out
}

// Get returns one theme by ID.
func (m *Manager) Get(id string) (*Theme, error) {
	if !themeIDPattern.MatchString(id) {
		return nil, errors.New("主题不存在")
	}
	t, ok := m.themes[id]
	if !ok {
		return nil, errors.New("主题不存在")
	}
	return t, nil
}

// Exists reports whether id is an installed theme.
func (m *Manager) Exists(id string) bool {
	_, ok := m.themes[id]
	return ok
}

func (t *Theme) safePath(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == IndexFile || name == ManifestFile || !fs.ValidPath(name) {
		return "", errors.New("文件不存在")
	}
	for _, part := range strings.Split(name, "/") {
		if part == "" || strings.HasPrefix(part, ".") {
			return "", errors.New("文件不存在")
		}
	}
	base, err := filepath.EvalSymlinks(t.dir)
	if err != nil {
		return "", err
	}
	path, err := filepath.EvalSymlinks(filepath.Join(base, filepath.FromSlash(name)))
	if err != nil {
		return "", err
	}
	if path != base && !strings.HasPrefix(path, base+string(filepath.Separator)) {
		return "", errors.New("文件不存在")
	}
	return path, nil
}

// Index returns the raw index.html. Callers inject configuration into it.
func (t *Theme) Index() ([]byte, error) {
	path, err := filepath.EvalSymlinks(filepath.Join(t.dir, IndexFile))
	if err != nil {
		return nil, err
	}
	base, err := filepath.EvalSymlinks(t.dir)
	if err != nil {
		return nil, err
	}
	if !strings.HasPrefix(path, base+string(filepath.Separator)) {
		return nil, errors.New("index.html 不在主题目录中")
	}
	return os.ReadFile(path)
}

// Open opens a static asset after rejecting traversal, hidden files and the
// manifest/index files. Symlinks that leave the theme directory are rejected.
func (t *Theme) Open(name string) (*os.File, fs.FileInfo, error) {
	path, err := t.safePath(name)
	if err != nil {
		return nil, nil, err
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		if err != nil {
			return nil, nil, err
		}
		return nil, nil, errors.New("文件不存在")
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	return file, info, nil
}

// ValidateConfig keeps only fields declared by the theme and validates their
// types. Select values must be one of the declared options.
func (t *Theme) ValidateConfig(values map[string]any) (map[string]any, error) {
	out := make(map[string]any, len(t.Fields))
	for _, field := range t.Fields {
		value, ok := values[field.FieldName]
		if !ok {
			continue
		}
		text, ok := value.(string)
		if !ok {
			return nil, fmt.Errorf("配置项 %s 应为文本", field.FieldName)
		}
		if len(text) > maxValueLen {
			return nil, fmt.Errorf("配置项 %s 过长", field.FieldName)
		}
		if field.FieldType == "select" {
			if _, exists := field.SelectOptions[text]; !exists {
				return nil, fmt.Errorf("配置项 %s 的值不在可选项中", field.FieldName)
			}
		}
		out[field.FieldName] = text
	}
	return out, nil
}

// Config merges theme defaults with saved values. Invalid saved values are
// ignored and fall back to the manifest default, so a changed theme cannot
// force unsafe or out-of-range values into the page.
func (t *Theme) Config(saved map[string]any) map[string]any {
	valid, err := t.ValidateConfig(saved)
	if err != nil {
		valid = map[string]any{}
	}
	out := make(map[string]any, len(t.Fields))
	for _, field := range t.Fields {
		if value, ok := valid[field.FieldName]; ok {
			out[field.FieldName] = value
			continue
		}
		if field.FieldType == "select" {
			if value, ok := field.DefaultValue.(string); ok {
				if _, exists := field.SelectOptions[value]; exists {
					out[field.FieldName] = value
					continue
				}
			}
			// Deterministic first option when the manifest has no valid default.
			keys := make([]string, 0, len(field.SelectOptions))
			for key := range field.SelectOptions {
				keys = append(keys, key)
			}
			slices.Sort(keys)
			if len(keys) > 0 {
				out[field.FieldName] = keys[0]
			}
			continue
		}
		if field.DefaultValue != nil {
			out[field.FieldName] = field.DefaultValue
			continue
		}
		out[field.FieldName] = ""
	}
	return out
}

// View is the admin-facing metadata.
type View struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Description string  `json:"description"`
	Version     string  `json:"version"`
	Fields      []Field `json:"fields"`
}

// View returns metadata without filesystem details.
func (t *Theme) View() View {
	return View{ID: t.ID, Name: t.Name, Description: t.Description, Version: t.Version, Fields: t.Fields}
}
