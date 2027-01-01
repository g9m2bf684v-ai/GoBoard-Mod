package service

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"goboard/internal/compat"
)

const (
	// legacySessionDefaultTTL is used when Redis reports -1 (no expiry). A
	// migrated session must not live forever in the target database.
	legacySessionDefaultTTL = 30 * 24 * time.Hour
	// legacySessionMaxTTL protects time arithmetic from a corrupt bundle.
	legacySessionMaxTTL = 10 * 365 * 24 * time.Hour
)

// LoadLegacySessionsJSON reads the backup bundle's sessions.json. Both a JSON
// array (the documented format) and JSON Lines are accepted. The reader is
// streaming so a large export does not need to be duplicated in memory.
func LoadLegacySessionsJSON(path string) ([]compat.ExportedSession, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("读取 sessions.json 失败：%w", err)
	}
	defer file.Close()
	reader := bufio.NewReader(file)
	if bom, err := reader.Peek(3); err == nil && bytes.Equal(bom, []byte{0xef, 0xbb, 0xbf}) {
		_, _ = reader.Discard(3)
	}
	// Skip leading whitespace without consuming the first JSON token.
	for {
		b, err := reader.Peek(1)
		if errors.Is(err, io.EOF) {
			return nil, errors.New("sessions.json 为空")
		}
		if err != nil {
			return nil, fmt.Errorf("读取 sessions.json 失败：%w", err)
		}
		switch b[0] {
		case ' ', '\t', '\r', '\n':
			_, _ = reader.ReadByte()
		default:
			goto decoded
		}
	}

decoded:
	first, err := reader.Peek(1)
	if err != nil {
		return nil, fmt.Errorf("读取 sessions.json 失败：%w", err)
	}
	decoder := json.NewDecoder(reader)
	var out []compat.ExportedSession
	isArray := first[0] == '['
	switch first[0] {
	case '[':
		if err := decoder.Decode(&out); err != nil {
			return nil, fmt.Errorf("sessions.json 不是有效的 JSON 数组：%w", err)
		}
		if out == nil {
			out = []compat.ExportedSession{}
		}
		var extra json.RawMessage
		if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
			if err == nil {
				return nil, errors.New("sessions.json 的 JSON 数组后还有多余内容")
			}
			return nil, fmt.Errorf("sessions.json 末尾格式不正确：%w", err)
		}
	case '{':
		for {
			var item compat.ExportedSession
			err := decoder.Decode(&item)
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				return nil, fmt.Errorf("sessions.json 不是有效的 JSON Lines：%w", err)
			}
			out = append(out, item)
		}
	default:
		return nil, errors.New("sessions.json 必须是 JSON 数组或 JSON Lines")
	}
	if len(out) == 0 && !isArray {
		return nil, errors.New("sessions.json 没有会话记录")
	}
	return out, nil
}

// importLegacySessions writes old auth_data GUIDs into the native session table.
// The target can then authenticate legacy App tokens without Redis. It runs in
// the import transaction, so a later failure rolls every session back as well.
func (r *importRun) importLegacySessions() error {
	if r.legacySessions == nil {
		return nil
	}
	const columns = "user_id, audience, legacy_guid, user_agent, ip, created_at, last_seen_at, expires_at"
	sessions := r.insert("session (" + columns + ")")
	count := ImportCount{Name: "旧版登录会话"}
	seen := map[string]int64{}
	now := r.now.UTC().Truncate(time.Second)

	for _, item := range r.legacySessions {
		keyUserID, keyOK := legacyKeyUserID(item.Key)
		userID := item.UserID
		if userID <= 0 {
			userID = keyUserID
		}
		if userID <= 0 {
			r.report.note("旧会话缺少有效的用户 ID，没有导入", clip(item.Key, 64))
			continue
		}
		if keyOK && keyUserID != userID {
			r.report.note("旧会话的 key 与 user_id 不一致，没有导入", fmt.Sprintf("用户 %d", userID))
			continue
		}
		if _, ok := r.users[userID]; !ok {
			r.report.note("用户不存在的旧会话，没有导入", fmt.Sprintf("用户 %d", userID))
			continue
		}
		ttl := legacySessionTTL(item.TTLms)
		if ttl == 0 {
			continue
		}
		if ttl < 0 {
			r.report.note("旧会话已过期或 TTL 无效，没有导入", fmt.Sprintf("用户 %d", userID))
			continue
		}
		parsed, err := compat.ParseSessions([]byte(item.RawPHPSerialize))
		if err != nil {
			r.report.note("PHP session 内容无法解析，整条 key 没有导入", fmt.Sprintf("用户 %d", userID))
			continue
		}
		expiresAt := now.Add(ttl)
		if !expiresAt.After(now) {
			continue
		}
		for guid, meta := range parsed {
			count.Read++
			if !legacyGUIDValid(guid) {
				r.report.note("会话 GUID 格式不正确，没有导入", fmt.Sprintf("用户 %d", userID))
				continue
			}
			if owner, ok := seen[guid]; ok {
				if owner != userID {
					r.report.note("会话 GUID 已属于其他用户，没有导入", fmt.Sprintf("用户 %d", userID))
				}
				continue
			}
			seen[guid] = userID
			createdAt := now
			if !meta.LoginAt.IsZero() && meta.LoginAt.Before(now) {
				createdAt = meta.LoginAt.UTC().Truncate(time.Second)
			}
			if err := sessions.add(userID, "user", guid, clip(meta.UserAgent, 255), clip(meta.IP, 64),
				createdAt, now, expiresAt); err != nil {
				return fmt.Errorf("导入用户 %d 的旧会话失败：%w", userID, err)
			}
			count.Imported++
		}
	}
	if err := sessions.flush(); err != nil {
		return err
	}
	r.report.Counts = append(r.report.Counts, count)
	return nil
}

// legacySessionTTL converts milliseconds to a duration. -1 (Redis no expiry)
// receives the documented 30-day migration TTL; -2 and non-positive TTLs are
// skipped. The result is zero for entries that must not be imported.
func legacySessionTTL(ms int64) time.Duration {
	switch {
	case ms == -1:
		return legacySessionDefaultTTL
	case ms <= 0:
		return 0
	case ms > legacySessionMaxTTL.Milliseconds():
		return legacySessionMaxTTL
	default:
		return time.Duration(ms) * time.Millisecond
	}
}

func legacyGUIDValid(guid string) bool {
	if guid == "" || len(guid) > 64 {
		return false
	}
	for i := 0; i < len(guid); i++ {
		if guid[i] <= 0x20 || guid[i] > 0x7e {
			return false
		}
	}
	return true
}

// legacyKeyUserID extracts the numeric user ID from
// <prefix>USER_SESSIONS_<id>. It is used to cross-check the exported user_id.
func legacyKeyUserID(key string) (int64, bool) {
	index := strings.LastIndex(key, "USER_SESSIONS_")
	if index < 0 {
		return 0, false
	}
	id, err := strconv.ParseInt(key[index+len("USER_SESSIONS_"):], 10, 64)
	if err != nil || id <= 0 {
		return 0, false
	}
	return id, true
}

// LegacySessionStats returns the number of Redis keys and the number of GUID
// sessions they contain. It is used by --dry-run to report how many App logins
// would be migrated without writing anything.
func LegacySessionStats(records []compat.ExportedSession) (keys, sessions int) {
	for _, item := range records {
		keys++
		parsed, err := compat.ParseSessions([]byte(item.RawPHPSerialize))
		if err == nil {
			sessions += len(parsed)
		}
	}
	return keys, sessions
}
