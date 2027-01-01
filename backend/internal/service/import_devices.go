package service

import (
	"cmp"
	"fmt"
	"time"

	"goboard/internal/legacy"
)

// importDevices 导入旧面板的 v2_user_devices。旧 V3Board 核心没有这张表，
// 但带设备管理的分支会有；不存在时整步跳过。设备的 status 原样保留（1 在线、
// 2 空闲/主动退出、3 被踢、4 等待），只对旧版本的非标准值做最小归一。
// session_id 不迁移：旧 V3Board 的 session 是 Redis GUID，无法对应 GoBoard
// 的 BIGINT session 行；保留 device_id 与状态即可避免上线瞬间重复登记设备。
func (r *importRun) importDevices() error {
	const columns = "user_id, device_id, session_id, name, platform, ua, ip, source, status, " +
		"login_at, last_active_at, logout_at, logout_type, cooldown_until, created_at, updated_at"
	withID := r.insert("v2_user_devices (id, " + columns + ")")
	withoutID := r.insert("v2_user_devices (" + columns + ")")

	err := r.optional("设备", "v2_user_devices", []string{"user_id", "device_id"}, func(row legacy.Row) (bool, error) {
		id, userID := row.Int("id"), row.Int("user_id")
		example := fmt.Sprintf("设备 %d", id)
		if _, ok := r.users[userID]; !ok {
			r.report.note("用户不存在的设备，没有导入", example)
			return false, nil
		}
		deviceID := row.Text("device_id")
		if deviceID == "" || len(deviceID) > 191 {
			r.report.note("设备标识为空或过长的设备，没有导入", example)
			return false, nil
		}

		originalStatus := 1
		if row.Has("status") {
			originalStatus = int(row.Int("status"))
		}
		status := legacyDeviceStatus(originalStatus)
		if row.Has("status") && status != originalStatus {
			r.report.note("旧设备状态已按 GoBoard 规则归一", fmt.Sprintf("%s（%d→%d）", example, originalStatus, status))
		}

		loginAt := legacyDeviceTime(row, "login_at")
		lastActiveAt := legacyDeviceTime(row, "last_active_at")
		if lastActiveAt == nil {
			lastActiveAt = loginAt
		}
		logoutAt := legacyDeviceTime(row, "logout_at")
		cooldownUntil := legacyDeviceTime(row, "cooldown_until")
		createdAt := legacyDeviceTime(row, "created_at")
		if createdAt == nil {
			createdAt = lastActiveAt
		}
		if createdAt == nil {
			t := r.now.UTC()
			createdAt = &t
		}
		updatedAt := legacyDeviceTime(row, "updated_at")
		if updatedAt == nil {
			updatedAt = createdAt
		}

		var logoutType any
		if row.Has("logout_type") {
			if v := clip(row.Text("logout_type"), 16); v != "" {
				logoutType = v
			}
		}
		name := cmp.Or(row.Text("name"), row.Text("device_name"))
		ua := cmp.Or(row.Text("ua"), row.Text("user_agent"))
		ip := cmp.Or(row.Text("ip"), row.Text("login_ip"))
		values := []any{
			userID, deviceID, nil, clip(name, 100), clip(row.Text("platform"), 32),
			clip(ua, 255), clip(ip, 64), clip(cmp.Or(row.Text("source"), "legacy"), 16),
			status, loginAt, lastActiveAt, logoutAt, logoutType, cooldownUntil, createdAt, updatedAt,
		}
		if id > 0 {
			return true, withID.add(append([]any{id}, values...)...)
		}
		return true, withoutID.add(values...)
	})
	if err != nil {
		return err
	}
	if err := withID.flush(); err != nil {
		return err
	}
	return withoutID.flush()
}

// legacyDeviceStatus 把旧面板设备状态映射为 GoBoard 的 1/2/3/4。
// 旧 V2Board/YouyiBoard 历史数据用 0 表示已退出、负数表示被踢。
func legacyDeviceStatus(status int) int {
	switch {
	case status >= 1 && status <= 4:
		return status
	case status < 0:
		return 3
	default:
		return 2
	}
}

// legacyDeviceTime 读取设备时间。旧表可能是 Unix 秒/毫秒，也可能是 DATETIME；
// 整数时间按 UTC 解释，DATETIME 按旧面板常用的 UTC+8 解释（与 import_history 一致）。
func legacyDeviceTime(row legacy.Row, column string) *time.Time {
	if !row.Has(column) {
		return nil
	}
	if n := row.Optional(column); n != nil {
		v := *n
		if v > 1_000_000_000_000 {
			v /= 1000
		}
		if v <= 0 {
			return nil
		}
		t := time.Unix(v, 0).UTC()
		return &t
	}
	return row.WallTime(column, legacyZone)
}
