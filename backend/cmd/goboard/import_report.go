package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"goboard/internal/config"
	"goboard/internal/service"
)

func printMissingSettings() {
	fmt.Println("CẢNH BÁO: thiếu settings.json; DB vẫn migrate bình thường.")
	fmt.Println("Cần nhập lại trong Admin: server_token/node_key, SMTP, cổng thanh toán, Telegram, app_name/app_url/subscribe_url.")
}

func printPostMigrationSummary(prep *legacyPrepared, report *service.ImportReport) {
	sessionsRead, sessionsImported := importCount(report, "旧版登录会话")
	settingsRead, settingsImported := importCount(report, "系统设置")
	fmt.Println("\n=== Tổng kết phiên / settings ===")
	fmt.Printf("Phiên cũ: đọc %d GUID, đã import %d\n", sessionsRead, sessionsImported)
	fmt.Printf("System settings: đọc %d, đã nạp %d\n", settingsRead, settingsImported)
	if prep.sessionsUsed && sessionsImported == 0 {
		fmt.Println("CẢNH BÁO: có nguồn phiên nhưng không import được GUID nào; kiểm tra sessions.json/Redis và App cũ.")
	}
	if prep.settingsUsed && settingsImported == 0 {
		fmt.Println("CẢNH BÁO: settings.json có dữ liệu nhưng không có setting nào được nạp; xem các mục 需要注意 ở trên.")
	}
	if !prep.settingsUsed && settingsImported == 0 {
		printMissingSettings()
	}
	if n := len(report.UnmappedExternal); n > 0 {
		fmt.Printf("External node chưa map được: %d (xem báo cáo unmapped_external_nodes.json)\n", n)
	}
}

func sourcePanel(prep *legacyPrepared) string {
	if prep == nil {
		return ""
	}
	if prep.manifest != nil {
		return prep.manifest.SourcePanel
	}
	if prep.env != nil {
		return "v3board"
	}
	return ""
}

func v3boardMigrationNeeded(prep *legacyPrepared, report *service.ImportReport) bool {
	if prep != nil && prep.env != nil {
		return true
	}
	if prep != nil && prep.manifest != nil {
		if prep.manifest.SourcePanel == "v3board" {
			return true
		}
		if prep.manifest.TableCounts["v2_user_devices"] > 0 {
			return true
		}
	}
	return importedDevices(report) > 0
}

func yamlPrefixes(prefixes []string) string {
	items := make([]string, len(prefixes))
	for i, prefix := range prefixes {
		items[i] = fmt.Sprintf("%q", prefix)
	}
	return strings.Join(items, ", ")
}

// printPostImportCompat prints a paste-ready compat block. When sessions were
// imported it deliberately leaves Redis prefixes commented: the imported
// session rows are primary and the old Redis can be shut down. Keeping the
// prefixes is optional fallback for sessions that were not imported.
func printPostImportCompat(prep *legacyPrepared, report *service.ImportReport) {
	redisDB := 1
	var prefixes []string
	if prep != nil && prep.manifest != nil {
		prefixes = append(prefixes, prep.manifest.RedisPrefixes...)
		redisDB = prep.manifest.RedisDB
	}
	if prep != nil && prep.env != nil && len(prefixes) == 0 {
		prefixes = append(prefixes, prep.env.LegacySessionPrefixes...)
		redisDB = prep.env.LegacySessionDB
	}
	redisAddr := ""
	if prep != nil && prep.env != nil {
		redisAddr = prep.env.RedisAddr
	}
	if redisAddr == "" {
		redisAddr = "127.0.0.1:6379"
	}
	_, sessionsImported := importCount(report, "旧版登录会话")

	fmt.Println("\n=== Cấu hình compat gợi ý (dán vào /etc/goboard/config.yaml) ===")
	fmt.Println("compat:")
	fmt.Println("  v2board_api: true")
	fmt.Println("  legacy_subscribe: true")
	fmt.Println("  legacy_callback: true")
	fmt.Printf("  v3board_migration: %t\n", v3boardMigrationNeeded(prep, report))
	fmt.Println("  legacy_sessions: true")
	if len(prefixes) > 0 && sessionsImported > 0 {
		fmt.Println("  # Redis không cần nữa. Bỏ # ở 3 dòng dưới nếu vẫn muốn Redis cũ làm fallback:")
		fmt.Printf("  # legacy_session_db: %d\n", redisDB)
		fmt.Printf("  # legacy_session_prefixes: [%s]\n", yamlPrefixes(prefixes))
		fmt.Println("# redis:")
		fmt.Printf("#   addr: %q\n", redisAddr)
		fmt.Println("#   password: \"\"  # điền REDIS_PASSWORD cũ nếu dùng fallback")
	} else if len(prefixes) > 0 {
		fmt.Printf("  legacy_session_db: %d\n", redisDB)
		fmt.Printf("  legacy_session_prefixes: [%s]\n", yamlPrefixes(prefixes))
		fmt.Println("redis:")
		fmt.Printf("  addr: %q\n", redisAddr)
		fmt.Println("  password: \"\"  # điền REDIS_PASSWORD cũ, không in ra màn hình")
	} else {
		fmt.Println("  # Chưa có legacy_session_prefixes. Nếu chưa import phiên, hãy chạy --v3board-env")
		fmt.Println("  # hoặc thêm legacy_session_db/legacy_session_prefixes từ .env cũ để bật Redis fallback.")
	}
	if prep != nil && prep.manifest != nil {
		fmt.Println("\nBật v3board_migration để scheduler không kick thiết bị vừa migrate; giữ nguyên cấu hình DB/Redis hiện có của GoBoard.")
	}
}

func unmappedReportPath(cfg *config.Config, o legacyImportOptions) string {
	if strings.TrimSpace(o.unmappedOut) != "" {
		return o.unmappedOut
	}
	name := "unmapped_external_nodes.json"
	if cfg != nil && cfg.BackupDir != "" {
		return filepath.Join(cfg.BackupDir, "import-reports", name)
	}
	return name
}

type unmappedExternalReport struct {
	GeneratedAt string                         `json:"generated_at"`
	SourcePanel string                         `json:"source_panel"`
	Count       int                            `json:"count"`
	Nodes       []service.UnmappedExternalNode `json:"nodes"`
}

func writeUnmappedExternalReport(path string, prep *legacyPrepared, nodes []service.UnmappedExternalNode) (string, error) {
	report := unmappedExternalReport{
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
		SourcePanel: sourcePanel(prep),
		Count:       len(nodes),
		Nodes:       nodes,
	}
	body, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return "", err
	}
	body = append(body, '\n')
	if dir := filepath.Dir(path); dir != "." && dir != "" {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return "", err
		}
	}
	if err := os.WriteFile(path, body, 0o600); err != nil {
		return "", err
	}
	if err := os.Chmod(path, 0o600); err != nil {
		return "", err
	}
	return path, nil
}
