package legacy

import (
	"database/sql/driver"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"

	"goboard/internal/billing"
	"goboard/internal/service"
	"goboard/internal/store"
	"goboard/internal/store/db"
)

func TestLegacyPlanContentAndTransferUnits(t *testing.T) {
	plan := db.Plan{TrafficLimit: 100 << 30, Description: `[{"feature":"A","support":true}]`}
	got := legacyPlan(plan)
	if got["transfer_enable"] != int64(100) {
		t.Fatalf("plan transfer_enable = %#v, want 100GB", got["transfer_enable"])
	}
	if got["content"] != `[{"feature":"A","support":true}]` {
		t.Fatalf("plan content = %#v", got["content"])
	}

	plan.Description = "Mô tả dạng Markdown"
	got = legacyPlan(plan)
	var features []map[string]any
	if err := json.Unmarshal([]byte(got["content"].(string)), &features); err != nil || len(features) != 1 {
		t.Fatalf("markdown content = %#v, err=%v", got["content"], err)
	}
	if features[0]["feature"] != plan.Description || features[0]["support"] != true {
		t.Fatalf("markdown feature = %#v", features)
	}

	plan.Description = ""
	if got := legacyPlan(plan); got["content"] != "[]" {
		t.Fatalf("empty content = %#v, want []", got["content"])
	}
}

func TestLegacyOrderCompatibilityFields(t *testing.T) {
	order := db.Order{
		OrderNo: "T202603300001", PlanID: 3, PlanName: "Basic", Period: billing.Quarterly,
		Status: billing.OrderCompleted, CouponDiscount: 100, UserDiscount: 50,
		TotalAmount: 1000, HandlingAmount: 10, CreatedAt: time.Unix(1700000000, 0),
	}
	got := legacyOrder(order, "user@example.com")
	if got["discount_amount"] != int64(150) {
		t.Fatalf("discount_amount = %#v, want 150", got["discount_amount"])
	}
	if got["cycle"] != "quarter_price" {
		t.Fatalf("cycle = %#v", got["cycle"])
	}
	if got["status"] != 1 {
		t.Fatalf("status = %#v, want 1", got["status"])
	}
	plan, ok := got["plan"].(gin.H)
	if !ok || plan["id"] != int64(3) || plan["name"] != "Basic" {
		t.Fatalf("plan = %#v", got["plan"])
	}
}

func TestLegacyNoticeTagsAlwaysArrayWithIOSFallback(t *testing.T) {
	if got := legacyNoticeTags(nil); len(got) != 1 || got[0] != "iOS" {
		t.Fatalf("empty tags = %#v, want [iOS]", got)
	}
	got := legacyNoticeTags(billing.Tags{"Android"})
	if len(got) != 1 || got[0] != "Android" {
		t.Fatalf("tags = %#v, want preserved", got)
	}
}

func TestLegacyCouponMapping(t *testing.T) {
	now := time.Unix(1700000000, 0)
	maxUses := int32(5)
	cp := db.Coupon{
		ID: 1, Code: "SPRING", Name: "Spring", Type: "amount", Value: 500, Enabled: true,
		MaxUses: &maxUses, UsedCount: 2, PlanIds: billing.PlanIDs{3}, Periods: billing.Periods{billing.Monthly},
		StartsAt: &now, CreatedAt: now, UpdatedAt: now,
	}
	got := legacyCoupon(cp)
	if got["type"] != 1 || got["value"] != int64(500) || got["show"] != 1 {
		t.Fatalf("coupon = %#v", got)
	}
	if plans := got["limit_plan_ids"].([]string); len(plans) != 1 || plans[0] != "3" {
		t.Fatalf("limit_plan_ids = %#v", got["limit_plan_ids"])
	}
	if periods := got["limit_period"].([]string); len(periods) != 1 || periods[0] != "month_price" {
		t.Fatalf("limit_period = %#v", got["limit_period"])
	}
	if got["limit_use"] != int32(3) || got["limit_use_with_user"] != nil {
		t.Fatalf("limits = %#v / %#v", got["limit_use"], got["limit_use_with_user"])
	}
}

func TestLegacySubscribeURL(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "https://panel.example.com/api/v1/user/getSubscribe", nil)
	if got := legacySubscribeURL(c, "https://panel.example.com/", "tok-1"); got != "https://panel.example.com/api/v1/client/subscribe?token=tok-1" {
		t.Fatalf("subscribe url = %q", got)
	}
	c.Request = httptest.NewRequest(http.MethodGet, "http://panel.example.com/api/v1/user/getSubscribe", nil)
	c.Request.Header.Set("X-Forwarded-Proto", "https")
	if got := legacySubscribeURL(c, "", "tok-1"); got != "https://panel.example.com/api/v1/client/subscribe?token=tok-1" {
		t.Fatalf("fallback subscribe url = %q", got)
	}
}

func orderColumns() []string {
	return []string{
		"id", "order_no", "user_id", "user_email", "plan_id", "plan_name", "idempotency_key", "type", "period", "status",
		"price", "coupon_id", "coupon_discount", "user_discount", "surplus_amount", "surplus_credit", "balance_amount",
		"total_amount", "handling_amount", "carried_traffic", "reset_log_id", "payment_id", "inviter_id", "commission_status",
		"commission_amount", "commission_paid", "created_at", "updated_at", "paid_at", "completed_at", "started_at",
	}
}

func orderRow(id int64, no string, created time.Time, period billing.Period, status billing.OrderStatus, couponDiscount, userDiscount, total, handling int64) []driver.Value {
	return []driver.Value{
		id, no, int64(1), "user@example.com", int64(3), "Basic", "key", "new", string(period), string(status),
		int64(1000), nil, couponDiscount, userDiscount, int64(0), int64(0), int64(0), total, handling,
		int64(0), int64(0), nil, nil, nil, int64(0), int64(0), created, created, created, created, nil,
	}
}

func newLegacyOrders(t *testing.T) (*store.Store, sqlmock.Sqlmock, *service.Orders) {
	t.Helper()
	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	s := &store.Store{Queries: db.New(sqlDB), DB: sqlDB}
	jobs := service.NewJobs(s)
	return s, mock, service.NewOrders(s, nil, nil, jobs)
}

func legacyUserContext(method, target, body string) (*gin.Context, *httptest.ResponseRecorder) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(method, target, strings.NewReader(body))
	if body != "" {
		c.Request.Header.Set("Content-Type", "application/json")
	}
	c.Set(userKey, &db.User{ID: 1, Email: "user@example.com"})
	return c, w
}

func TestOrderCheckoutAlreadyProcessingReturnsSuccess(t *testing.T) {
	_, mock, orders := newLegacyOrders(t)
	now := time.Now().UTC().Truncate(time.Second)
	mock.ExpectQuery(`FROM orders WHERE order_no = \? AND user_id = \?`).WithArgs("T1", int64(1)).
		WillReturnRows(sqlmock.NewRows(orderColumns()).AddRow(orderRow(1, "T1", now, billing.Monthly, billing.OrderProcessing, 0, 0, 0, 0)...))
	h := &Handler{Orders: orders}
	c, w := legacyUserContext(http.MethodPost, "/api/v1/user/order/checkout", `{"trade_no":"T1","method":0}`)
	h.orderCheckout(c)
	if w.Code != http.StatusOK {
		t.Fatalf("checkout status = %d: %s", w.Code, w.Body.String())
	}
	var body struct {
		Type int  `json:"type"`
		Data bool `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || body.Type != -1 || !body.Data {
		t.Fatalf("checkout body = %s, err=%v", w.Body.String(), err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestOrderDetailCompatibilityResponse(t *testing.T) {
	_, mock, orders := newLegacyOrders(t)
	now := time.Now().UTC().Truncate(time.Second)
	mock.ExpectQuery(`FROM orders WHERE order_no = \? AND user_id = \?`).WithArgs("T2", int64(1)).
		WillReturnRows(sqlmock.NewRows(orderColumns()).AddRow(orderRow(2, "T2", now, billing.Quarterly, billing.OrderCompleted, 100, 50, 1000, 10)...))
	h := &Handler{Orders: orders}
	c, w := legacyUserContext(http.MethodGet, "/api/v1/user/order/detail?trade_no=T2", "")
	h.orderDetail(c)
	if w.Code != http.StatusOK {
		t.Fatalf("detail status = %d: %s", w.Code, w.Body.String())
	}
	var body struct {
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Data["discount_amount"] != float64(150) || body.Data["cycle"] != "quarter_price" || body.Data["status"] != float64(1) {
		t.Fatalf("detail data = %#v", body.Data)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestOrderFetchSortsByCreatedAt(t *testing.T) {
	_, mock, orders := newLegacyOrders(t)
	old, fresh := time.Unix(1700000000, 0), time.Unix(1700000100, 0)
	mock.ExpectQuery(`SELECT COUNT\(\*\) FROM orders`).WithArgs(int64(1), "", "").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(int64(2)))
	mock.ExpectQuery(`FROM orders\s+WHERE user_id = \? AND \(\? = '' OR status = \?\)\s+ORDER BY id DESC`).
		WithArgs(int64(1), "", "", int64(100), int64(0)).
		WillReturnRows(sqlmock.NewRows(orderColumns()).
			AddRow(orderRow(2, "T-OLD", old, billing.Monthly, billing.OrderCompleted, 0, 0, 0, 0)...).
			AddRow(orderRow(1, "T-NEW", fresh, billing.Monthly, billing.OrderCompleted, 0, 0, 0, 0)...))
	h := &Handler{Orders: orders}
	c, w := legacyUserContext(http.MethodGet, "/api/v1/user/order/fetch", "")
	h.orderFetch(c)
	if w.Code != http.StatusOK {
		t.Fatalf("fetch status = %d: %s", w.Code, w.Body.String())
	}
	var body struct {
		Data []map[string]any `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || len(body.Data) != 2 {
		t.Fatalf("fetch body = %s, err=%v", w.Body.String(), err)
	}
	if body.Data[0]["trade_no"] != "T-NEW" {
		t.Fatalf("first order = %#v, want newest by created_at", body.Data[0])
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestCouponCheckHandler(t *testing.T) {
	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	s := &store.Store{Queries: db.New(sqlDB), DB: sqlDB}
	now := time.Now().UTC().Truncate(time.Second)
	mock.ExpectBegin()
	mock.ExpectQuery(`FROM coupon WHERE code = \? FOR UPDATE`).WithArgs("SPRING").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "code", "name", "type", "value", "enabled", "max_uses", "max_per_user", "used_count",
			"plan_ids", "periods", "starts_at", "ends_at", "batch_id", "created_at", "updated_at",
		}).AddRow(int64(1), "SPRING", "Spring", "amount", int64(500), true, nil, nil, int32(0),
			[]byte("[3]"), []byte(`["monthly"]`), nil, nil, nil, now, now))
	mock.ExpectCommit()
	h := &Handler{Coupons: service.NewCoupons(s)}
	c, w := legacyUserContext(http.MethodPost, "/api/v1/user/coupon/check", `{"code":"spring","plan_id":3}`)
	h.couponCheck(c)
	if w.Code != http.StatusOK {
		t.Fatalf("coupon status = %d: %s", w.Code, w.Body.String())
	}
	var body struct {
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Data["id"] != float64(1) || body.Data["type"] != float64(1) {
		t.Fatalf("coupon data = %#v", body.Data)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestInputKeepsQueryParamsWithJSONContentType(t *testing.T) {
	c, _ := legacyUserContext(http.MethodPost, "/api/v1/user/order/save?plan_id=3&period=month_price", `{"unrelated":true}`)
	in := input(c)
	if text(in, "plan_id") != "3" || text(in, "period") != "month_price" {
		t.Fatalf("query params lost with JSON content type: %#v", in)
	}

	c, _ = legacyUserContext(http.MethodPost, "/api/v1/user/coupon/check", `{"code":"SPRING","plan_id":3}`)
	in = input(c)
	if text(in, "code") != "SPRING" || text(in, "plan_id") != "3" {
		t.Fatalf("JSON params not merged: %#v", in)
	}
}

func TestLegacyGatewayNames(t *testing.T) {
	for code, want := range map[string]string{
		"epay": "EPay", "alipay_f2f": "AlipayF2F", "btcpay": "BTCPay", "coinpayments": "CoinPayments", "mgate": "MGate", "other": "other",
	} {
		if got := legacyGatewayName(code); got != want {
			t.Fatalf("legacyGatewayName(%q) = %q, want %q", code, got, want)
		}
	}
}

func TestOrderFetchStatusFilter(t *testing.T) {
	_, mock, orders := newLegacyOrders(t)
	now := time.Now().UTC().Truncate(time.Second)
	mock.ExpectQuery(`SELECT COUNT\(\*\) FROM orders`).WithArgs(int64(1), "", "").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(int64(2)))
	mock.ExpectQuery(`FROM orders\s+WHERE user_id = \? AND \(\? = '' OR status = \?\)\s+ORDER BY id DESC`).
		WithArgs(int64(1), "", "", int64(100), int64(0)).
		WillReturnRows(sqlmock.NewRows(orderColumns()).
			AddRow(orderRow(2, "T-PENDING", now, billing.Monthly, billing.OrderPending, 0, 0, 100, 0)...).
			AddRow(orderRow(1, "T-DONE", now, billing.Monthly, billing.OrderCompleted, 0, 0, 0, 0)...))
	h := &Handler{Orders: orders}
	c, w := legacyUserContext(http.MethodGet, "/api/v1/user/order/fetch?status=1", "")
	h.orderFetch(c)
	if w.Code != http.StatusOK {
		t.Fatalf("fetch status = %d: %s", w.Code, w.Body.String())
	}
	var body struct {
		Data []map[string]any `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || len(body.Data) != 1 {
		t.Fatalf("fetch body = %s, err=%v", w.Body.String(), err)
	}
	if body.Data[0]["trade_no"] != "T-DONE" {
		t.Fatalf("filtered order = %#v", body.Data[0])
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestPaymentMethodCompatibilityResponse(t *testing.T) {
	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	s := &store.Store{Queries: db.New(sqlDB), DB: sqlDB}
	now := time.Now().UTC().Truncate(time.Second)
	mock.ExpectQuery(`FROM payment ORDER BY sort, id`).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "token", "gateway", "name", "icon_url", "gateway_config", "notify_origin",
			"fee_fixed", "fee_rate", "exchange_rate", "enabled", "sort", "created_at", "updated_at",
		}).AddRow(int64(1), "tok", "epay", "EPay", "https://img.example/epay.png", []byte("{}"), "",
			int64(0), int32(250), "", true, int32(1), now, now))
	h := &Handler{Payments: service.NewPayments(s, nil, nil)}
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/user/order/getPaymentMethod", nil)
	h.orderPaymentMethods(c)
	if w.Code != http.StatusOK {
		t.Fatalf("payment methods status = %d: %s", w.Code, w.Body.String())
	}
	var body struct {
		Data []map[string]any `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || len(body.Data) != 1 {
		t.Fatalf("payment methods body = %s, err=%v", w.Body.String(), err)
	}
	if body.Data[0]["payment"] != "EPay" || body.Data[0]["handling_fee_percent"] != "2.50" {
		t.Fatalf("payment method = %#v", body.Data[0])
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestLegacyWeeklyPeriod(t *testing.T) {
	if parsePeriod("week_price") != billing.Weekly || legacyPeriod(billing.Weekly) != "week_price" {
		t.Fatalf("weekly period mapping failed: %q / %q", parsePeriod("week_price"), legacyPeriod(billing.Weekly))
	}
}
