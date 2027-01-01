package bundle

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type archiveEntry struct {
	name string
	body []byte
	mode int64
	link string
}

func checksums(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	slices.Sort(names)
	var out strings.Builder
	for _, name := range names {
		hash := sha256.Sum256(files[name])
		out.WriteString(hex.EncodeToString(hash[:]))
		out.WriteString("  ")
		out.WriteString(name)
		out.WriteByte('\n')
	}
	return []byte(out.String())
}

func gzipBytes(t *testing.T, body []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	if _, err := gz.Write(body); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func buildArchive(t *testing.T, files map[string][]byte, extra []archiveEntry) string {
	t.Helper()
	manifest := `{"bundle_version":"1.0","source_panel":"v3board","exported_at":"2027-01-01T00:00:00Z","db_name":"v2board","app_url":"https://old.example.com","redis_db":1,"redis_prefixes":["p:"],"session_count":1,"has_settings":true,"has_sessions":true,"table_counts":{"v2_user":1},"warnings":[]}`
	files["manifest.json"] = []byte(manifest)
	if _, exists := files["SHA256SUMS"]; !exists {
		files["SHA256SUMS"] = checksums(t, map[string][]byte{
			"database.sql.gz": files["database.sql.gz"],
			"settings.json":   files["settings.json"],
			"sessions.json":   files["sessions.json"],
			"manifest.json":   files["manifest.json"],
		})
	}
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	entries := []archiveEntry{
		{name: "./", mode: 0o700},
		{name: "./database.sql.gz", body: files["database.sql.gz"], mode: 0o600},
		{name: "./settings.json", body: files["settings.json"], mode: 0o600},
		{name: "./sessions.json", body: files["sessions.json"], mode: 0o600},
		{name: "./manifest.json", body: files["manifest.json"], mode: 0o600},
		{name: "./SHA256SUMS", body: files["SHA256SUMS"], mode: 0o600},
	}
	entries = append(entries, extra...)
	for _, entry := range entries {
		header := &tar.Header{Name: entry.name, Mode: entry.mode, Size: int64(len(entry.body))}
		if entry.link != "" {
			header.Typeflag = tar.TypeSymlink
			header.Linkname = entry.link
			header.Size = 0
		}
		if entry.name == "./" {
			header.Typeflag = tar.TypeDir
			header.Size = 0
		}
		if err := tw.WriteHeader(header); err != nil {
			t.Fatal(err)
		}
		if entry.link == "" && header.Typeflag != tar.TypeDir {
			if _, err := tw.Write(entry.body); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "bundle.tar.gz")
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func validFiles(t *testing.T) map[string][]byte {
	return map[string][]byte{
		"database.sql.gz": gzipBytes(t, []byte("CREATE TABLE v2_user (id int);")),
		"settings.json":   []byte(`{"app_name":"Example","server_token":"secret"}`),
		"sessions.json":   []byte(`[{"key":"p:USER_SESSIONS_1","user_id":1,"raw_php_serialize":"a:1:{s:36:\"11111111-1111-1111-1111-111111111111\";a:1:{s:2:\"ip\";s:7:\"1.2.3.4\";}}","ttl_ms":1000}]`),
	}
}

func TestOpenValidBundleVerifiesAndCleansUp(t *testing.T) {
	path := buildArchive(t, validFiles(t), nil)
	b, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	dir := b.BaseDir
	if b.Manifest.SourcePanel != "v3board" || b.Manifest.DBName != "v2board" || !b.HasSettings || !b.HasSessions {
		t.Fatalf("manifest = %+v", b.Manifest)
	}
	if _, err := os.Stat(b.DatabaseSQL); err != nil {
		t.Fatalf("database file not extracted: %v", err)
	}
	if err := b.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("extraction directory still exists: %v", err)
	}
}

func TestOpenRejectsBadChecksum(t *testing.T) {
	files := validFiles(t)
	files["SHA256SUMS"] = []byte(strings.Repeat("0", 64) + "  database.sql.gz\n")
	path := buildArchive(t, files, nil)
	if _, err := Open(path); err == nil || !strings.Contains(err.Error(), "SHA256") {
		t.Fatalf("err = %v, want checksum failure", err)
	}
}

func TestOpenRejectsUnlistedFile(t *testing.T) {
	extra := []archiveEntry{{name: "./evil.txt", body: []byte("not covered"), mode: 0o600}}
	path := buildArchive(t, validFiles(t), extra)
	if _, err := Open(path); err == nil || !strings.Contains(err.Error(), "未列入") {
		t.Fatalf("err = %v, want unlisted-file failure", err)
	}
}

func TestOpenRejectsTraversalAndSymlink(t *testing.T) {
	t.Run("traversal", func(t *testing.T) {
		extra := []archiveEntry{{name: "../escape", body: []byte("x"), mode: 0o600}}
		path := buildArchive(t, validFiles(t), extra)
		if _, err := Open(path); err == nil || !strings.Contains(err.Error(), "越界") {
			t.Fatalf("err = %v, want traversal failure", err)
		}
	})
	t.Run("symlink", func(t *testing.T) {
		extra := []archiveEntry{{name: "./link", mode: 0o777, link: "/etc/passwd"}}
		path := buildArchive(t, validFiles(t), extra)
		if _, err := Open(path); err == nil || !strings.Contains(err.Error(), "普通文件") {
			t.Fatalf("err = %v, want symlink failure", err)
		}
	})
}
