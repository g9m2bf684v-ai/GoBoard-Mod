package risk

import (
	"bufio"
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"

	"goboard/internal/service"
	"goboard/internal/store"
	storedb "goboard/internal/store/db"
)

type testSettings struct{ s *service.Settings }

func (t testSettings) Get() *service.Settings { return t.s }

func testService(t *testing.T, st service.RiskSettings) (*Service, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	store := &store.Store{Queries: storedb.New(db), DB: db}
	now := func() time.Time { return time.Unix(2000, 0) }
	svc := &Service{
		store: store, settings: testSettings{s: &service.Settings{Risk: st}}, now: now,
		subs: newCounterSet(100, 64, now), logins: newCounterSet(100, 64, now), hits: map[int64]int64{},
		adminCache: map[string]adminCacheEntry{},
		adminIP:    func(context.Context, netip.Addr) (bool, error) { return false, nil },
	}
	return svc, mock
}

func baseRisk() service.RiskSettings {
	return service.RiskSettings{
		Enabled: true, BlockStatusCode: 403, AutoBanEnabled: true, AutoBanThreshold: 5, AutoBanWindowSecond: 3600,
		LoginScanEnabled: false, LoginScanThreshold: 5, LoginScanWindowSecond: 600, AutoBanSeconds: 0,
		CommonUserAgents: []string{"clash"}, ActivityEnabled: false, ActivityRetentionDays: 30,
	}
}

func expectAutoBan(mock sqlmock.Sqlmock, ip, source string) {
	// The hitting request itself is included in hit_count, so a new ban starts at 1.
	mock.ExpectExec(`(?s)INSERT INTO v2_ip_blacklist.*ON DUPLICATE KEY UPDATE.*`).
		WithArgs(ip, "", source, sqlmock.AnyArg(), int64(1), sqlmock.AnyArg(), nil, sqlmock.AnyArg(), sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectQuery(`SELECT id, ip, expires_at FROM v2_ip_blacklist`).WillReturnRows(
		sqlmock.NewRows([]string{"id", "ip", "expires_at"}).AddRow(int64(1), ip, nil))
}

func TestObserveSubscriptionBansDistinctUsers(t *testing.T) {
	svc, mock := testService(t, baseRisk())
	for i := int64(1); i < 5; i++ {
		if svc.ObserveSubscription(context.Background(), i, "203.0.113.5", "odd-agent/1") {
			t.Fatalf("banned too early at %d", i)
		}
	}
	expectAutoBan(mock, "203.0.113.5", "auto_ua")
	if !svc.ObserveSubscription(context.Background(), 5, "203.0.113.5", "odd-agent/1") {
		t.Fatal("fifth distinct user must trigger ban")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestObserveSubscriptionSkipsKnownUserAgent(t *testing.T) {
	svc, _ := testService(t, baseRisk())
	for i := int64(1); i <= 10; i++ {
		if svc.ObserveSubscription(context.Background(), i, "203.0.113.6", "ClashMeta/1.18") {
			t.Fatal("known UA must not ban")
		}
	}
}

func TestLoginScanOffByDefault(t *testing.T) {
	svc, _ := testService(t, baseRisk())
	for i := int64(1); i <= 10; i++ {
		if svc.ObserveLogin(context.Background(), i, "203.0.113.7", "browser") {
			t.Fatal("login scan must be off")
		}
	}
}

func TestLoginScanBansDistinctUsers(t *testing.T) {
	st := baseRisk()
	st.LoginScanEnabled = true
	svc, mock := testService(t, st)
	for i := int64(1); i < 5; i++ {
		if svc.ObserveLogin(context.Background(), i, "203.0.113.8", "browser") {
			t.Fatalf("banned too early at %d", i)
		}
	}
	expectAutoBan(mock, "203.0.113.8", "auto_login")
	if !svc.ObserveLogin(context.Background(), 5, "203.0.113.8", "browser") {
		t.Fatal("fifth login user must trigger ban")
	}
}

func TestRemoveBlacklistClearsRAMCounters(t *testing.T) {
	svc, mock := testService(t, baseRisk())
	svc.subs.Add(netip.MustParseAddr("203.0.113.9"), 1, time.Hour)
	mock.ExpectQuery(`SELECT ip FROM v2_ip_blacklist WHERE id = \?`).WithArgs(int64(4)).
		WillReturnRows(sqlmock.NewRows([]string{"ip"}).AddRow("203.0.113.9"))
	mock.ExpectExec(`DELETE FROM v2_ip_blacklist WHERE id = \?`).WithArgs(int64(4)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery(`SELECT id, ip, expires_at FROM v2_ip_blacklist`).
		WillReturnRows(sqlmock.NewRows([]string{"id", "ip", "expires_at"}))
	if err := svc.RemoveBlacklist(context.Background(), 4); err != nil {
		t.Fatal(err)
	}
	if svc.subs.Len() != 0 {
		t.Fatalf("RAM counters remain: %d", svc.subs.Len())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestMiddleware403EmptyAndProxyHeaders(t *testing.T) {
	gin.SetMode(gin.TestMode)
	st := baseRisk()
	svc, _ := testService(t, st)
	svc.matcher.Store(&matcher{exact: map[netip.Addr]banEntry{netip.MustParseAddr("203.0.113.5"): {id: 1}}})
	r := gin.New()
	if err := r.SetTrustedProxies(nil); err != nil {
		t.Fatal(err)
	}
	r.Use(svc.Middleware())
	r.GET("/x", func(c *gin.Context) { c.Status(http.StatusOK) })

	// From an untrusted peer, X-Forwarded-For must not make the app believe it is banned.
	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	req.RemoteAddr = "198.51.100.10:1234"
	req.Header.Set("X-Forwarded-For", "203.0.113.5")
	req.Header.Set("CF-Connecting-IP", "203.0.113.5")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("spoofed header blocked: %d", w.Code)
	}

	// The real banned peer gets an empty 403.
	req = httptest.NewRequest(http.MethodGet, "/x", nil)
	req.RemoteAddr = "203.0.113.5:1234"
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusForbidden || w.Body.Len() != 0 {
		t.Fatalf("block = %d %q", w.Code, w.Body.String())
	}
}

func TestWriteBlocked444HijacksConnection(t *testing.T) {
	gin.SetMode(gin.TestMode)
	st := baseRisk()
	st.BlockStatusCode = 444
	svc, _ := testService(t, st)
	w := &hijackRecorder{header: http.Header{}}
	c, _ := gin.CreateTestContext(w)
	svc.writeBlocked(c, 444)
	if !w.closed {
		t.Fatal("connection was not closed")
	}
}

type hijackRecorder struct {
	header http.Header
	closed bool
}

func (w *hijackRecorder) Header() http.Header       { return w.header }
func (w *hijackRecorder) Write([]byte) (int, error) { return 0, nil }
func (w *hijackRecorder) WriteHeader(int)           {}
func (w *hijackRecorder) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	return &closeConn{w: w}, nil, nil
}

type closeConn struct{ w *hijackRecorder }

func (c *closeConn) Read([]byte) (int, error)         { return 0, nil }
func (c *closeConn) Write(b []byte) (int, error)      { return len(b), nil }
func (c *closeConn) Close() error                     { c.w.closed = true; return nil }
func (c *closeConn) LocalAddr() net.Addr              { return fakeAddr{} }
func (c *closeConn) RemoteAddr() net.Addr             { return fakeAddr{} }
func (c *closeConn) SetDeadline(time.Time) error      { return nil }
func (c *closeConn) SetReadDeadline(time.Time) error  { return nil }
func (c *closeConn) SetWriteDeadline(time.Time) error { return nil }

type fakeAddr struct{}

func (fakeAddr) Network() string { return "tcp" }
func (fakeAddr) String() string  { return "127.0.0.1:0" }

type fakeGeo struct{ region string }

func (f fakeGeo) Locate(string) string        { return f.region }
func (f fakeGeo) LocateShort(string) string   { return f.region }
func (f fakeGeo) LocateDisplay(string) string { return f.region }
func (f fakeGeo) Close()                      {}

func TestRecordActivityStoresGeolocationAndTruncatedUA(t *testing.T) {
	svc, mock := testService(t, func() service.RiskSettings {
		st := baseRisk()
		st.ActivityEnabled = true
		return st
	}())
	svc.geo = fakeGeo{region: "Testland"}
	ua := strings.Repeat("a", 300)
	raw := strings.Repeat("a", 255)
	hash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	_ = hash
	mock.ExpectExec(`(?s)INSERT INTO v2_risk_activity.*ON DUPLICATE KEY UPDATE.*`).
		WithArgs(int64(7), "login", "203.0.113.5", "Testland", raw, sqlmock.AnyArg(), sqlmock.AnyArg(),
			sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(1, 1))
	svc.recordActivity(context.Background(), 7, "login", netip.MustParseAddr("203.0.113.5"), ua)
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestFlushHitsAddsToBlacklist(t *testing.T) {
	svc, mock := testService(t, baseRisk())
	mock.ExpectExec(`(?s)UPDATE v2_ip_blacklist SET hit_count = hit_count \+ \?, last_blocked_at = \?, updated_at = \? WHERE id = \?`).
		WithArgs(int64(2), sqlmock.AnyArg(), sqlmock.AnyArg(), int64(42)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	svc.recordHit(42)
	svc.recordHit(42)
	svc.flushHits(context.Background())
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestMiddlewareBypassesNodeAndAdminIP(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc, _ := testService(t, baseRisk())
	svc.matcher.Store(&matcher{exact: map[netip.Addr]banEntry{netip.MustParseAddr("203.0.113.5"): {id: 1}}})
	svc.adminIP = func(context.Context, netip.Addr) (bool, error) { return true, nil }
	r := gin.New()
	r.Use(svc.Middleware())
	r.GET("/api/v1/server/UniProxy/user", func(c *gin.Context) { c.Status(http.StatusOK) })
	r.GET("/x", func(c *gin.Context) { c.Status(http.StatusOK) })
	for _, path := range []string{"/api/v1/server/UniProxy/user", "/x"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.RemoteAddr = "203.0.113.5:1234"
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("%s = %d", path, w.Code)
		}
	}
}

func TestRecordActivityAsyncBatchAndQueueDrop(t *testing.T) {
	st := baseRisk()
	st.ActivityEnabled = true
	svc, mock := testService(t, st)
	svc.activityStarted.Store(true)
	svc.activityCh = make(chan activityEvent, 1)
	item := activityEvent{userID: 7, event: "login", ip: "203.0.113.5", ua: "x", hash: "h", hour: time.Unix(0, 0), now: time.Unix(0, 0)}
	mock.ExpectExec(`(?s)INSERT INTO v2_risk_activity .*ON DUPLICATE KEY UPDATE .*GREATEST.*`).
		WithArgs(int64(7), "login", "203.0.113.5", "", "x", "h", sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
			int64(8), "login", "203.0.113.6", "", "y", "h2", sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(1, 2))
	svc.writeActivityBatch(context.Background(), []activityEvent{item, {userID: 8, event: "login", ip: "203.0.113.6", ua: "y", hash: "h2"}})
	// Fill the bounded queue: the next record must be dropped instead of blocking.
	svc.recordActivity(context.Background(), 7, "login", netip.MustParseAddr("203.0.113.5"), "x")
	svc.recordActivity(context.Background(), 7, "login", netip.MustParseAddr("203.0.113.5"), "x")
	if got := svc.activityDrops.Load(); got != 1 {
		t.Fatalf("drops = %d, want 1", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
