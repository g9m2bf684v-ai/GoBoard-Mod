package service

import (
	"context"
	"fmt"
	"strings"

	"goboard/internal/legacy"
	"goboard/internal/store"
)

// ImportValidation 是 --dry-run 的只读检查结果。它不执行任何 INSERT/UPDATE/DDL。
type ImportValidation struct {
	Counts   []ImportCount
	Issues   []string
	Warnings []string
}

type legacyTableCheck struct {
	name     string
	table    string
	required []string
	optional bool
}

var legacyRequiredTables = []legacyTableCheck{
	{name: "权限组", table: "v2_server_group"},
	{name: "套餐", table: "v2_plan", required: []string{"group_id", "transfer_enable"}},
	{name: "用户", table: "v2_user", required: []string{"email", "password", "uuid", "token", "transfer_enable", "expired_at"}},
	{name: "优惠券", table: "v2_coupon", required: []string{"code", "type", "value", "limit_period"}},
	{name: "订单", table: "v2_order", required: []string{"period", "status", "total_amount"}},
	{name: "佣金记录", table: "v2_commission_log", required: []string{"trade_no", "get_amount"}},
	{name: "邀请码", table: "v2_invite_code", required: []string{"code", "status"}},
	{name: "工单", table: "v2_ticket", required: []string{"subject", "level", "status"}},
	{name: "工单消息", table: "v2_ticket_message"},
	{name: "公告", table: "v2_notice", required: []string{"title", "content"}},
	{name: "知识库", table: "v2_knowledge", required: []string{"language", "category", "title", "body"}},
}

var legacyOptionalTables = []legacyTableCheck{
	{name: "支付方式", table: "v2_payment", required: []string{"payment", "config"}, optional: true},
	{name: "设备", table: "v2_user_devices", required: []string{"user_id", "device_id"}, optional: true},
	{name: "流量重置记录", table: "v2_traffic_reset_logs", required: []string{"user_id", "reset_time", "old_upload", "old_download"}, optional: true},
	{name: "外部节点", table: "v2_server_external", required: []string{"name", "config"}, optional: true},
	{name: "节点流量统计", table: "v2_stat_server", required: []string{"server_id", "u", "d", "record_at"}, optional: true},
	{name: "用户流量统计", table: "v2_stat_user", required: []string{"user_id", "server_rate", "u", "d", "record_at"}, optional: true},
	{name: "邮件记录", table: "v2_mail_log", required: []string{"email", "subject", "template_name"}, optional: true},
	{name: "操作日志", table: "v2_admin_audit_log", required: []string{"admin_id", "method", "uri"}, optional: true},
	{name: "路由规则", table: "v2_server_route", required: []string{"remarks"}, optional: true},
	{name: "邮件模板", table: "v2_mail_templates", required: []string{"name", "subject", "content"}, optional: true},
	{name: "订阅模板", table: "v2_subscribe_templates", required: []string{"name", "content"}, optional: true},
	{name: "礼品卡模板", table: "v2_gift_card_template", required: []string{"name", "type", "rewards"}, optional: true},
	{name: "礼品卡兑换码", table: "v2_gift_card_code", required: []string{"template_id", "code", "status"}, optional: true},
	{name: "礼品卡使用记录", table: "v2_gift_card_usage", required: []string{"code_id", "user_id", "rewards_given"}, optional: true},
	{name: "礼品卡", table: "v2_giftcard", required: []string{"code", "type", "value"}, optional: true},
}

// ValidateLegacyImport 在写入前检查源库的必需表/列、主表行数和潜在唯一键冲突。
// 它只使用 legacy.Source 的只读事务，不连接也不修改目标库。为兼容旧调用，
// 重复邮箱在这里按 warning 处理；CLI 使用 ValidateLegacyImportWithOptions
// 并传 DuplicateEmailError，让管理员先决定 skip/rename。
func ValidateLegacyImport(ctx context.Context, source *legacy.Source) (*ImportValidation, error) {
	return ValidateLegacyImportWithOptions(ctx, source, LegacyImportOptions{DuplicateEmails: DuplicateEmailSkip})
}

// ValidateLegacyImportWithOptions is the preflight used by `goboard import --dry-run`.
func ValidateLegacyImportWithOptions(ctx context.Context, source *legacy.Source, options LegacyImportOptions) (*ImportValidation, error) {
	policy, err := normalizeDuplicatePolicy(options.DuplicateEmails)
	if err != nil {
		return nil, err
	}
	out := &ImportValidation{}
	check := func(specs []legacyTableCheck) error {
		for _, spec := range specs {
			exists, err := source.Exists(ctx, spec.table)
			if err != nil {
				return err
			}
			if !exists {
				if !spec.optional {
					out.Issues = append(out.Issues, fmt.Sprintf("旧库缺少必需表 %s（%s）", spec.table, spec.name))
				}
				continue
			}
			cols, err := source.Columns(ctx, spec.table)
			if err != nil {
				return err
			}
			have := make(map[string]bool, len(cols))
			for _, c := range cols {
				have[strings.ToLower(c)] = true
			}
			for _, col := range spec.required {
				if !have[strings.ToLower(col)] {
					out.Issues = append(out.Issues, fmt.Sprintf("旧表 %s 缺少必需列 %s（%s）", spec.table, col, spec.name))
				}
			}
			n, err := source.Count(ctx, spec.table)
			if err != nil {
				return err
			}
			out.Counts = append(out.Counts, ImportCount{Name: spec.table, Read: int(n)})
		}
		return nil
	}
	if err := check(legacyRequiredTables); err != nil {
		return nil, err
	}
	if err := check(legacyOptionalTables); err != nil {
		return nil, err
	}
	// 节点表有两种布局：新版统一 v2_server，旧版每种协议一张 v2_server_<kind>。
	// importer 在同一时刻只读一种布局，校验/对账也按它实际会读的表来。
	serverTables, err := legacyServerTablesPresent(ctx, source)
	if err != nil {
		return nil, err
	}
	if len(serverTables) == 0 {
		out.Issues = append(out.Issues, "旧库没有 v2_server 或 v2_server_<protocol> 节点表")
	}
	for _, table := range serverTables {
		cols, err := source.Columns(ctx, table)
		if err != nil {
			return nil, err
		}
		have := make(map[string]bool, len(cols))
		for _, c := range cols {
			have[strings.ToLower(c)] = true
		}
		for _, col := range []string{"name", "host", "port", "server_port", "rate"} {
			if !have[col] {
				out.Issues = append(out.Issues, fmt.Sprintf("旧节点表 %s 缺少必需列 %s", table, col))
			}
		}
		n, err := source.Count(ctx, table)
		if err != nil {
			return nil, err
		}
		out.Counts = append(out.Counts, ImportCount{Name: table, Read: int(n)})
	}

	// YouyiBoard/V3Board fork 的外部节点使用另一套 config JSON（protocol/host/
	// port/auth...），GoBoard-Mod 的 external node config 是 node.Config+Client；
	// 目前不做自动转换，有数据时必须在 report 里显式提示，避免静默丢失。
	if exists, err := source.Exists(ctx, "v2_server_external"); err != nil {
		return nil, err
	} else if exists {
		n, err := source.Count(ctx, "v2_server_external")
		if err != nil {
			return nil, err
		}
		if n > 0 {
			out.Warnings = append(out.Warnings, fmt.Sprintf("v2_server_external có %d dòng: tự chuyển các trường cơ bản; bản ghi không map được sẽ ghi vào unmapped_external_nodes.json", n))
		}
	}

	// 唯一键/潜在冲突。旧库导入器会修正常见用户冲突，但订单号/设备键会直接失败。
	columnCache := map[string]map[string]bool{}
	columnsOf := func(table string) (map[string]bool, error) {
		if have, ok := columnCache[table]; ok {
			return have, nil
		}
		cols, err := source.Columns(ctx, table)
		if err != nil {
			return nil, err
		}
		have := make(map[string]bool, len(cols))
		for _, c := range cols {
			have[strings.ToLower(c)] = true
		}
		columnCache[table] = have
		return have, nil
	}
	duplicates := func(table, where, groupBy, label string, need []string, fatal bool) error {
		exists, err := source.Exists(ctx, table)
		if err != nil || !exists {
			return err
		}
		have, err := columnsOf(table)
		if err != nil {
			return err
		}
		for _, c := range need {
			if !have[strings.ToLower(c)] {
				return nil
			}
		}
		n, err := source.CountDuplicates(ctx, table, where, groupBy)
		if err != nil {
			return err
		}
		if n == 0 {
			return nil
		}
		msg := fmt.Sprintf("%s 有 %d 组重复（%s）", label, n, groupBy)
		if fatal {
			out.Issues = append(out.Issues, msg)
		} else {
			out.Warnings = append(out.Warnings, msg)
		}
		return nil
	}
	for _, d := range []struct {
		table, where, groupBy, label string
		need                         []string
		fatal                        bool
	}{
		{"v2_user", "email IS NOT NULL AND email <> ''", "TRIM(LOWER(email))", "v2_user.email", []string{"email"}, policy == DuplicateEmailError},
		{"v2_user", "token IS NOT NULL AND token <> ''", "token", "v2_user.token", []string{"token"}, false},
		{"v2_user", "uuid IS NOT NULL AND uuid <> ''", "uuid", "v2_user.uuid", []string{"uuid"}, false},
		{"v2_user", "telegram_id IS NOT NULL AND telegram_id <> 0", "telegram_id", "v2_user.telegram_id", []string{"telegram_id"}, false},
		{"v2_order", "trade_no IS NOT NULL AND trade_no <> ''", "trade_no", "v2_order.trade_no", []string{"trade_no"}, true},
		{"v2_coupon", "code IS NOT NULL AND code <> ''", "LOWER(code)", "v2_coupon.code", []string{"code"}, false},
		{"v2_invite_code", "code IS NOT NULL AND code <> ''", "code", "v2_invite_code.code", []string{"code"}, false},
		{"v2_user_devices", "user_id IS NOT NULL AND device_id IS NOT NULL", "user_id, device_id", "v2_user_devices(user_id,device_id)", []string{"user_id", "device_id"}, true},
	} {
		if err := duplicates(d.table, d.where, d.groupBy, d.label, d.need, d.fatal); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// TargetImportBlockers 检查目标库是否已有业务数据。它在 store.Connect（不执行
// 迁移）后调用，因此 --dry-run 不会因为检查而修改目标库。缺失的表视为尚未
// 初始化，不构成阻塞。
func TargetImportBlockers(ctx context.Context, s *store.Store) ([]string, error) {
	exists, err := targetTables(ctx, s)
	if err != nil {
		return nil, err
	}
	checks := []struct {
		table, where, label string
	}{
		{"user", "WHERE NOT is_admin", "user (非管理员)"},
		{"server_group", "", "server_group"},
		{"plan", "", "plan"},
		{"server", "", "server"},
		{"coupon", "", "coupon"},
		{"orders", "", "orders"},
		{"invite_code", "", "invite_code"},
		{"ticket", "", "ticket"},
		{"notice", "", "notice"},
		{"knowledge", "", "knowledge"},
		{"payment", "", "payment"},
		{"audit_rule", "", "audit_rule"},
		{"gift_card_template", "", "gift_card_template"},
		{"stat_server", "", "stat_server"},
		{"v2_user_devices", "", "v2_user_devices"},
		{"v2_server_external", "", "v2_server_external"},
	}
	var blockers []string
	for _, c := range checks {
		if !exists[c.table] {
			continue
		}
		query := "SELECT COUNT(*) FROM `" + c.table + "` " + c.where
		var n int64
		if err := s.DB.QueryRowContext(ctx, query).Scan(&n); err != nil {
			return nil, err
		}
		if n > 0 {
			blockers = append(blockers, fmt.Sprintf("%s: %d dòng", c.label, n))
		}
	}
	return blockers, nil
}

// targetTables 返回目标库中存在的表名。调用前目标库必须可连接。
func targetTables(ctx context.Context, s *store.Store) (map[string]bool, error) {
	var dbName string
	if err := s.DB.QueryRowContext(ctx, "SELECT DATABASE()").Scan(&dbName); err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT TABLE_NAME FROM information_schema.TABLES
		WHERE TABLE_SCHEMA = ? AND TABLE_TYPE = 'BASE TABLE'`, dbName)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		out[name] = true
	}
	return out, rows.Err()
}

// ImportCountPair 是一张旧表与导入后目标表的行数对照。
type ImportCountPair struct {
	SourceTable, TargetTable string
	Source, Target           int64
}

// VerifyImportCounts 在导入提交后对照旧库与 GoBoard 的业务表行数。源表不存在
// 时跳过（例如 V3Board 没有设备表）；目标表缺失时 Target 为 -1，由调用方显示为 ?。
func VerifyImportCounts(ctx context.Context, source *legacy.Source, s *store.Store) ([]ImportCountPair, error) {
	targets, err := targetTables(ctx, s)
	if err != nil {
		return nil, err
	}
	targetCount := func(table string) (int64, error) {
		if !targets[table] {
			return -1, nil
		}
		var n int64
		if err := s.DB.QueryRowContext(ctx, "SELECT COUNT(*) FROM `"+table+"`").Scan(&n); err != nil {
			return 0, err
		}
		return n, nil
	}
	mappings := []struct{ source, target string }{
		{"v2_user", "user"}, {"v2_plan", "plan"}, {"v2_order", "orders"}, {"v2_coupon", "coupon"},
		{"v2_payment", "payment"}, {"v2_invite_code", "invite_code"}, {"v2_commission_log", "commission_log"},
		{"v2_notice", "notice"}, {"v2_knowledge", "knowledge"}, {"v2_ticket", "ticket"},
		{"v2_ticket_message", "ticket_message"}, {"v2_server_group", "server_group"},
		{"v2_user_devices", "v2_user_devices"}, {"v2_server_external", "v2_server_external"},
		{"v2_stat_server", "stat_server"}, {"v2_stat_user", "stat_user"},
		{"v2_traffic_reset_logs", "traffic_reset_log"}, {"v2_mail_templates", "mail_template"},
	}
	out := make([]ImportCountPair, 0, len(mappings)+1)
	for _, m := range mappings {
		exists, err := source.Exists(ctx, m.source)
		if err != nil {
			return nil, err
		}
		if !exists {
			continue
		}
		src, err := source.Count(ctx, m.source)
		if err != nil {
			return nil, err
		}
		dst, err := targetCount(m.target)
		if err != nil {
			return nil, err
		}
		out = append(out, ImportCountPair{SourceTable: m.source, TargetTable: m.target, Source: src, Target: dst})
	}
	// 节点表可能是统一表，也可能是每种协议一张；与目标 server 总数对照。
	serverTables, err := legacyServerTablesPresent(ctx, source)
	if err != nil {
		return nil, err
	}
	if len(serverTables) > 0 {
		var servers int64
		for _, table := range serverTables {
			n, err := source.Count(ctx, table)
			if err != nil {
				return nil, err
			}
			servers += n
		}
		dst, err := targetCount("server")
		if err != nil {
			return nil, err
		}
		out = append(out, ImportCountPair{SourceTable: "v2_server*", TargetTable: "server", Source: servers, Target: dst})
	}
	return out, nil
}

// legacyServerTablesPresent 返回 importer 实际会读取的节点表。统一表 v2_server
// 存在时只读它（与 readServers 一致），否则返回存在的 v2_server_<kind> 表。
func legacyServerTablesPresent(ctx context.Context, source *legacy.Source) ([]string, error) {
	if ok, err := source.Exists(ctx, "v2_server"); err != nil {
		return nil, err
	} else if ok {
		return []string{"v2_server"}, nil
	}
	var out []string
	for _, kind := range legacyServerTables {
		table := "v2_server_" + kind
		if ok, err := source.Exists(ctx, table); err != nil {
			return nil, err
		} else if ok {
			out = append(out, table)
		}
	}
	return out, nil
}
