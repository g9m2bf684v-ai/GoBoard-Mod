package legacy

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"

	"goboard/internal/compat"
	"goboard/internal/config"
	"goboard/internal/store"
	"goboard/internal/store/db"
)

type fakeSessions struct {
	session compat.Session
	found   bool
	err     error
	calls   int
}

func (f *fakeSessions) Lookup(context.Context, int64, string) (compat.Session, bool, error) {
	f.calls++
	return f.session, f.found, f.err
}
func (*fakeSessions) Close() error { return nil }

func v3Token(t *testing.T, secret []byte, id int64, guid string) string {
	t.Helper()
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{"id": id, "session": guid}).SignedString(secret)
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func authRequest(token string) (*gin.Context, *httptest.ResponseRecorder) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	req := httptest.NewRequest(http.MethodGet, "http://panel.example.com/api/v1/user/info", nil)
	req.Header.Set("Authorization", token)
	c.Request = req
	return c, w
}

func TestLegacySessionAuthentication(t *testing.T) {
	gin.SetMode(gin.TestMode)
	secret := []byte("goboard-secret-that-does-not-match-old-app-key")
	oldAppKey := []byte("old-v3board-app-key")
	user := &db.User{ID: 7}
	h := &Handler{
		JWTSecret:  secret,
		Sessions:   &fakeSessions{session: compat.Session{IP: "203.0.113.7", LoginAt: time.Now()}, found: true},
		userLookup: func(context.Context, int64) (*db.User, error) { return user, nil },
	}
	c, _ := authRequest(v3Token(t, oldAppKey, 7, "guid-7"))
	got, sessionID, ok := h.authenticate(c, false)
	if !ok || got.ID != 7 || sessionID != 0 {
		t.Fatalf("legacy user auth = %+v, %d, %v", got, sessionID, ok)
	}
	if !isLegacySession(c) {
		t.Fatal("legacy session marker not set")
	}

	// 普通用户的旧会话不能进入管理端兼容接口。
	c, _ = authRequest(v3Token(t, oldAppKey, 7, "guid-7"))
	if _, _, ok := h.authenticate(c, true); ok {
		t.Fatal("non-admin legacy session must not authenticate admin routes")
	}
	user.IsAdmin = true
	c, _ = authRequest(v3Token(t, oldAppKey, 7, "guid-7"))
	if _, _, ok := h.authenticate(c, true); !ok {
		t.Fatal("admin legacy session should authenticate admin routes")
	}
}

func TestLegacySessionRequiresRedisMatch(t *testing.T) {
	gin.SetMode(gin.TestMode)
	secret := []byte("secret")
	h := &Handler{
		JWTSecret:  secret,
		Sessions:   &fakeSessions{found: false},
		userLookup: func(context.Context, int64) (*db.User, error) { return &db.User{ID: 9}, nil },
	}
	c, _ := authRequest(v3Token(t, secret, 9, "missing-guid"))
	if _, _, ok := h.authenticate(c, false); ok {
		t.Fatal("token whose session is absent from Redis must be rejected")
	}
}

func TestLegacySessionDisabled(t *testing.T) {
	gin.SetMode(gin.TestMode)
	secret := []byte("secret")
	h := &Handler{
		JWTSecret:  secret,
		Sessions:   nil,
		userLookup: func(context.Context, int64) (*db.User, error) { return &db.User{ID: 9}, nil },
	}
	c, _ := authRequest(v3Token(t, secret, 9, "guid"))
	if _, _, ok := h.authenticate(c, false); ok {
		t.Fatal("legacy token must be rejected when legacy_sessions is disabled")
	}
}

func TestLegacySessionRedisErrorDoesNotPanic(t *testing.T) {
	gin.SetMode(gin.TestMode)
	secret := []byte("secret")
	h := &Handler{
		JWTSecret:  secret,
		Sessions:   &fakeSessions{err: context.DeadlineExceeded},
		userLookup: func(context.Context, int64) (*db.User, error) { return &db.User{ID: 9}, nil },
	}
	c, _ := authRequest(v3Token(t, secret, 9, "guid"))
	if _, _, ok := h.authenticate(c, false); ok {
		t.Fatal("Redis lookup failure must fail closed")
	}
}

func TestLegacySessionFromDatabaseWithoutRedis(t *testing.T) {
	gin.SetMode(gin.TestMode)
	secret := []byte("goboard-secret-that-does-not-match-old-app-key")
	oldAppKey := []byte("old-v3board-app-key")
	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	now := time.Now().UTC().Truncate(time.Second)
	mock.ExpectQuery(`SELECT id, user_agent, ip, created_at, last_seen_at, expires_at\s+FROM session\s+WHERE user_id = \? AND audience = 'user' AND legacy_guid = \? AND expires_at > \?\s+LIMIT 1`).
		WithArgs(int64(7), "guid-7", sqlmock.AnyArg()).
		WillReturnRows(sqlmock.NewRows([]string{"id", "user_agent", "ip", "created_at", "last_seen_at", "expires_at"}).
			AddRow(int64(55), "OldApp/1.0", "203.0.113.7", now.Add(-time.Hour), now, now.Add(24*time.Hour)))
	h := &Handler{
		JWTSecret: secret,
		Compat:    config.CompatConfig{LegacySessions: true},
		Store:     &store.Store{Queries: db.New(sqlDB), DB: sqlDB},
		userLookup: func(context.Context, int64) (*db.User, error) {
			return &db.User{ID: 7}, nil
		},
	}
	c, _ := authRequest(v3Token(t, oldAppKey, 7, "guid-7"))
	got, sessionID, ok := h.authenticate(c, false)
	if !ok || got.ID != 7 || sessionID != 55 {
		t.Fatalf("DB legacy auth = user %+v, session %d, ok %v", got, sessionID, ok)
	}
	if isLegacySession(c) {
		t.Fatal("imported database session must not be marked as a Redis-only session")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestLegacySessionFromDatabaseMissingAndNoRedis(t *testing.T) {
	gin.SetMode(gin.TestMode)
	secret := []byte("goboard-secret-that-does-not-match-old-app-key")
	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	mock.ExpectQuery(`FROM session`).WithArgs(int64(9), "missing-guid", sqlmock.AnyArg()).
		WillReturnRows(sqlmock.NewRows([]string{"id", "user_agent", "ip", "created_at", "last_seen_at", "expires_at"}))
	h := &Handler{
		JWTSecret: secret,
		Compat:    config.CompatConfig{LegacySessions: true},
		Store:     &store.Store{Queries: db.New(sqlDB), DB: sqlDB},
		userLookup: func(context.Context, int64) (*db.User, error) {
			return &db.User{ID: 9}, nil
		},
	}
	c, _ := authRequest(v3Token(t, []byte("old"), 9, "missing-guid"))
	if _, _, ok := h.authenticate(c, false); ok {
		t.Fatal("missing DB session must be rejected when Redis is disabled")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
