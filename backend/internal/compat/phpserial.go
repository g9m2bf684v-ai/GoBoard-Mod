package compat

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"time"
)

// phpValue 解析 PHP serialize() 的最小集合。v3board 的 USER_SESSIONS 是普通数组，
// 不包含对象、引用或自定义序列化；遇到这些类型直接视为无法解析。
type phpParser struct {
	src []byte
	pos int
}

func parsePHPSessions(raw []byte, session string) (Session, bool) {
	sessions, err := ParseSessions(raw)
	if err != nil {
		return Session{}, false
	}
	meta, ok := sessions[session]
	return meta, ok
}

// ParseSessions parses the complete top-level GUID map stored in
// USER_SESSIONS_<userID>. V2Board-style panels normally write one GUID, but
// forks can keep several; the migration imports every GUID it can prove.
//
// The metadata is best-effort: a malformed entry still keeps its GUID because
// the GUID is the credential the old App presents in auth_data. Unknown values
// are rejected instead of partially parsed.
func ParseSessions(raw []byte) (map[string]Session, error) {
	v, err := phpUnserialize(raw)
	if err != nil {
		return nil, err
	}
	top, ok := v.(map[string]any)
	if !ok {
		return nil, errors.New("PHP session value is not an array")
	}
	if len(top) == 0 {
		return nil, errors.New("PHP session array is empty")
	}
	out := make(map[string]Session, len(top))
	for guid, value := range top {
		if guid == "" {
			continue
		}
		entry, _ := value.(map[string]any)
		meta := Session{IP: phpString(entry["ip"]), UserAgent: phpString(entry["ua"])}
		if at := phpInt(entry["login_at"]); at > 0 {
			meta.LoginAt = time.Unix(at, 0).UTC()
		}
		out[guid] = meta
	}
	if len(out) == 0 {
		return nil, errors.New("PHP session array has no usable GUID")
	}
	return out, nil
}

func phpUnserialize(src []byte) (any, error) {
	p := &phpParser{src: src}
	v, err := p.value()
	if err != nil {
		return nil, err
	}
	// 数组/标量本身的 ';' 已消费；这里只拒绝对后续数据的静默忽略。
	if p.pos != len(p.src) {
		return nil, fmt.Errorf("PHP 反序列化：位置 %d 存在多余数据", p.pos)
	}
	return v, nil
}

func (p *phpParser) errf(format string, args ...any) error {
	return fmt.Errorf("PHP 反序列化（位置 %d）：%s", p.pos, fmt.Sprintf(format, args...))
}

func (p *phpParser) expect(c byte) error {
	if p.pos >= len(p.src) || p.src[p.pos] != c {
		return p.errf("期望 %q", c)
	}
	p.pos++
	return nil
}

func (p *phpParser) token() string {
	start := p.pos
	for p.pos < len(p.src) && p.src[p.pos] != ';' && p.src[p.pos] != ':' {
		p.pos++
	}
	return string(p.src[start:p.pos])
}

func (p *phpParser) value() (any, error) {
	if p.pos >= len(p.src) {
		return nil, errors.New("PHP 反序列化：数据提前结束")
	}
	kind := p.src[p.pos]
	p.pos++
	switch kind {
	case 'N':
		if err := p.expect(';'); err != nil {
			return nil, err
		}
		return nil, nil
	case 'b':
		if err := p.expect(':'); err != nil {
			return nil, err
		}
		v := p.token()
		if err := p.expect(';'); err != nil {
			return nil, err
		}
		switch v {
		case "0":
			return false, nil
		case "1":
			return true, nil
		}
		return nil, p.errf("非法布尔值 %q", v)
	case 'i':
		if err := p.expect(':'); err != nil {
			return nil, err
		}
		v := p.token()
		if err := p.expect(';'); err != nil {
			return nil, err
		}
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return nil, p.errf("非法整数 %q", v)
		}
		return n, nil
	case 'd':
		if err := p.expect(':'); err != nil {
			return nil, err
		}
		v := p.token()
		if err := p.expect(';'); err != nil {
			return nil, err
		}
		switch v {
		case "NAN":
			return math.NaN(), nil
		case "INF":
			return math.Inf(1), nil
		case "-INF":
			return math.Inf(-1), nil
		}
		n, err := strconv.ParseFloat(v, 64)
		if err != nil {
			return nil, p.errf("非法浮点数 %q", v)
		}
		return n, nil
	case 's':
		if err := p.expect(':'); err != nil {
			return nil, err
		}
		n, err := p.byteLength()
		if err != nil {
			return nil, err
		}
		if err := p.expect(':'); err != nil {
			return nil, err
		}
		if err := p.expect('"'); err != nil {
			return nil, err
		}
		if n > len(p.src)-p.pos {
			return nil, p.errf("字符串长度 %d 超出剩余数据", n)
		}
		s := string(p.src[p.pos : p.pos+n])
		p.pos += n
		if err := p.expect('"'); err != nil {
			return nil, err
		}
		if err := p.expect(';'); err != nil {
			return nil, err
		}
		return s, nil
	case 'a':
		return p.array()
	case 'O', 'C', 'R', 'r':
		return nil, p.errf("不支持的对象/引用类型 %q", kind)
	default:
		return nil, p.errf("未知类型 %q", kind)
	}
}

func (p *phpParser) byteLength() (int, error) {
	v := p.token()
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 {
		return 0, p.errf("非法长度 %q", v)
	}
	return n, nil
}

func (p *phpParser) array() (any, error) {
	if err := p.expect(':'); err != nil {
		return nil, err
	}
	count, err := p.byteLength()
	if err != nil {
		return nil, err
	}
	if err := p.expect(':'); err != nil {
		return nil, err
	}
	if err := p.expect('{'); err != nil {
		return nil, err
	}
	out := make(map[string]any, count)
	for range count {
		key, err := p.value()
		if err != nil {
			return nil, err
		}
		val, err := p.value()
		if err != nil {
			return nil, err
		}
		out[phpKey(key)] = val
	}
	if err := p.expect('}'); err != nil {
		return nil, err
	}
	return out, nil
}

func phpKey(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case int64:
		return strconv.FormatInt(x, 10)
	case bool:
		if x {
			return "1"
		}
		return "0"
	case nil:
		return ""
	case float64:
		return strconv.FormatFloat(x, 'g', -1, 64)
	default:
		return fmt.Sprint(x)
	}
}

func phpString(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case []byte:
		return string(x)
	case nil:
		return ""
	default:
		return fmt.Sprint(x)
	}
}

func phpInt(v any) int64 {
	switch x := v.(type) {
	case int64:
		return x
	case int:
		return int64(x)
	case float64:
		return int64(x)
	case string:
		n, _ := strconv.ParseInt(x, 10, 64)
		return n
	default:
		return 0
	}
}
