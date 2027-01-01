package compat

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"

	"goboard/internal/config"
)

func sessionFixture(guid, ip string, loginAt int64, ua string) string {
	meta := fmt.Sprintf(`a:3:{s:2:"ip";s:%d:"%s";s:8:"login_at";i:%d;s:2:"ua";s:%d:"%s";}`,
		len(ip), ip, loginAt, len(ua), ua)
	return fmt.Sprintf(`a:1:{s:%d:"%s";%s}`, len(guid), guid, meta)
}

func TestParsePHPSessions(t *testing.T) {
	const guid = "0f8c0e3c-1111-2222-3333-444455556666"
	raw := sessionFixture(guid, "203.0.113.7", 1700000000, "ClashX")
	got, ok := parsePHPSessions([]byte(raw), guid)
	if !ok {
		t.Fatal("session not found")
	}
	if got.IP != "203.0.113.7" || got.UserAgent != "ClashX" || got.LoginAt.Unix() != 1700000000 {
		t.Fatalf("session = %+v", got)
	}
	if _, ok := parsePHPSessions([]byte(raw), "other-guid"); ok {
		t.Fatal("unexpected session hit")
	}
	if _, ok := parsePHPSessions([]byte(raw[:len(raw)-2]), guid); ok {
		t.Fatal("truncated serialized session must not parse")
	}
}

func TestParsePHPSessionsHandlesBinaryLengths(t *testing.T) {
	// ua 中含引号和反斜杠时只能按 PHP 字节长度读取，不能按字符串结束符切分。
	const guid = "sess-1"
	ua := `Clash "Pro" \ test`
	raw := sessionFixture(guid, "2001:db8::1", 1700000001, ua)
	got, ok := parsePHPSessions([]byte(raw), guid)
	if !ok {
		t.Fatal("session not found")
	}
	if got.UserAgent != ua {
		t.Fatalf("ua = %q, want %q", got.UserAgent, ua)
	}
}

type fakeGetter struct {
	keys []string
	vals map[string]string
	nil  map[string]bool
}

func (f *fakeGetter) Get(_ context.Context, key string) *redis.StringCmd {
	f.keys = append(f.keys, key)
	if f.nil[key] {
		return redis.NewStringResult("", redis.Nil)
	}
	return redis.NewStringResult(f.vals[key], nil)
}

func TestLookupTriesPrefixesInOrder(t *testing.T) {
	const guid = "0f8c0e3c-1111-2222-3333-444455556666"
	raw := sessionFixture(guid, "203.0.113.7", 1700000000, "ClashX")
	first, second := "first:", "second:"
	fake := &fakeGetter{
		vals: map[string]string{first + "USER_SESSIONS_42": raw},
		nil:  map[string]bool{"first:USER_SESSIONS_42": true},
	}
	// 第一个前缀没有键，第二个前缀命中，验证 fallback 顺序。
	fake.vals[second+"USER_SESSIONS_42"] = raw
	s := newStoreForTest(fake, []string{first, second})
	got, ok, err := s.Lookup(context.Background(), 42, guid)
	if err != nil || !ok {
		t.Fatalf("Lookup = %+v, %v, %v", got, ok, err)
	}
	if len(fake.keys) != 2 || fake.keys[0] != first+"USER_SESSIONS_42" {
		t.Fatalf("keys = %v", fake.keys)
	}
}

func TestLookupNoPrefixMatch(t *testing.T) {
	fake := &fakeGetter{nil: map[string]bool{"p:USER_SESSIONS_7": true}}
	s := newStoreForTest(fake, []string{"p:"})
	if _, ok, err := s.Lookup(context.Background(), 7, "guid"); err != nil || ok {
		t.Fatalf("Lookup = %v, %v", ok, err)
	}
}

func TestOpenStoreDisabledDoesNotConnect(t *testing.T) {
	store, err := OpenStore(context.Background(), config.CompatConfig{LegacySessions: false}, config.RedisConfig{Addr: "127.0.0.1:1"})
	if err != nil {
		t.Fatal(err)
	}
	if store != nil {
		t.Fatal("legacy_sessions=false must not initialize a Redis store")
	}
}

func TestOpenStoreEnabledConnects(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if _, err := OpenStore(ctx, config.CompatConfig{LegacySessions: true, LegacySessionPrefixes: []string{"p:"}}, config.RedisConfig{Addr: "127.0.0.1:1"}); err == nil {
		t.Fatal("expected connection error for an unreachable Redis address")
	}
}

func TestNewStoreRequiresPrefix(t *testing.T) {
	if _, err := NewStore(context.Background(), config.RedisConfig{Addr: "127.0.0.1:6379"}, 1, []string{"  "}); err == nil {
		t.Fatal("expected prefix validation error")
	}
}

func TestParseSessionsReturnsEveryGUID(t *testing.T) {
	first := `s:4:"g-01";a:3:{s:2:"ip";s:7:"1.2.3.4";s:8:"login_at";i:1700000000;s:2:"ua";s:4:"test";}`
	second := `s:4:"g-02";a:2:{s:2:"ip";s:7:"5.6.7.8";s:2:"ua";s:3:"app";}`
	raw := "a:2:{" + first + second + "}"
	got, err := ParseSessions([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got["g-01"].IP != "1.2.3.4" || got["g-02"].UserAgent != "app" {
		t.Fatalf("sessions = %#v", got)
	}
	if _, err := ParseSessions([]byte("a:0:{}")); err == nil {
		t.Fatal("empty session array must be rejected")
	}
	if _, err := ParseSessions([]byte("not-serialized")); err == nil {
		t.Fatal("unparseable value must be rejected")
	}
}

func TestOpenStoreWithoutPrefixUsesImportedSessionsOnly(t *testing.T) {
	store, err := OpenStore(context.Background(), config.CompatConfig{LegacySessions: true}, config.RedisConfig{Addr: "127.0.0.1:1"})
	if err != nil || store != nil {
		t.Fatalf("OpenStore = %v, %v; want nil store without Redis fallback", store, err)
	}
}

func TestLookupPrefixAlreadyIncludesUserSessions(t *testing.T) {
	const guid = "0f8c0e3c-1111-2222-3333-444455556666"
	raw := sessionFixture(guid, "203.0.113.7", 1700000000, "ClashX")
	fake := &fakeGetter{vals: map[string]string{"USER_SESSIONS_42": raw}}
	s := newStoreForTest(fake, []string{"USER_SESSIONS_"})
	if _, ok, err := s.Lookup(context.Background(), 42, guid); err != nil || !ok {
		t.Fatalf("Lookup = %v, %v", ok, err)
	}
	if len(fake.keys) != 1 || fake.keys[0] != "USER_SESSIONS_42" {
		t.Fatalf("keys = %v", fake.keys)
	}
}
