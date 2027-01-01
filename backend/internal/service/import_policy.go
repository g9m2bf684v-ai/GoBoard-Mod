package service

import (
	"fmt"
	"strings"
)

// DuplicateEmailPolicy controls what happens when two source users normalize to
// the same email address. The CLI default is error so a dry-run makes the admin
// decide explicitly; skip and rename are opt-in.
type DuplicateEmailPolicy string

const (
	DuplicateEmailError  DuplicateEmailPolicy = "error"
	DuplicateEmailSkip   DuplicateEmailPolicy = "skip"
	DuplicateEmailRename DuplicateEmailPolicy = "rename"
)

// LegacyImportOptions are non-DB import choices that affect preflight and the
// transaction. Zero values are intentionally conservative.
type LegacyImportOptions struct {
	DuplicateEmails DuplicateEmailPolicy
}

// ParseDuplicateEmailPolicy validates the CLI/API value.
func ParseDuplicateEmailPolicy(policy DuplicateEmailPolicy) (DuplicateEmailPolicy, error) {
	return normalizeDuplicatePolicy(policy)
}

func normalizeDuplicatePolicy(policy DuplicateEmailPolicy) (DuplicateEmailPolicy, error) {
	switch strings.ToLower(strings.TrimSpace(string(policy))) {
	case "", string(DuplicateEmailError):
		return DuplicateEmailError, nil
	case string(DuplicateEmailSkip):
		return DuplicateEmailSkip, nil
	case string(DuplicateEmailRename):
		return DuplicateEmailRename, nil
	default:
		return "", fmt.Errorf("--allow-duplicate-email 只能是 error、skip 或 rename")
	}
}

// legacyUniqueEmail builds a deterministic collision-free address. It keeps
// the original domain and adds +<user id>, which is accepted by the normal
// registration validator and still delivers mail in most providers.
func legacyUniqueEmail(email string, id int64, taken map[string]bool) (string, error) {
	at := strings.LastIndexByte(email, '@')
	if at <= 0 || at == len(email)-1 {
		return "", fmt.Errorf("无法为重复邮箱生成新地址：%s", email)
	}
	local, domain, suffix := email[:at], email[at+1:], fmt.Sprintf("%d", id)
	for attempt := 0; attempt < 1000; attempt++ {
		tag := suffix
		if attempt > 0 {
			tag = fmt.Sprintf("%s-%d", suffix, attempt)
		}
		head := local
		if len(head)+1+len(tag) > 64 {
			keep := 64 - 1 - len(tag)
			if keep < 1 {
				keep = 1
			}
			head = head[:keep]
		}
		candidate := head + "+" + tag + "@" + domain
		normalized, err := normalizeEmail(candidate)
		if err != nil || taken[normalized] {
			continue
		}
		return normalized, nil
	}
	return "", fmt.Errorf("无法为重复邮箱生成新地址：%s", email)
}
