package v2node

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/vmihailenco/msgpack/v5"

	"goboard/internal/service"
	"goboard/internal/store/db"
	v2 "goboard/internal/v2node"
)

type fakeBackend struct {
	mu           sync.Mutex
	server       *db.Server
	machine      *v2.Machine
	users        []v2.User
	config       *v2.NodeConfig
	alive        map[int64]int
	pushed       map[int64][2]int64
	aliveData    map[int64][]string
	enroll       *v2.EnrollResult
	machineCfg   *v2.MachineConfig
	nodeErrors   []v2.NodeError
	auditRules   []v2.AuditRule
	auditRecords []v2.AuditRecord
	metrics      map[int64]v2.Metrics
	seenToken    string
	seenNodeID   int64
	seenNodeType string
	seenAuth     bool
	failAuth     bool
}

func (f *fakeBackend) AuthenticateNode(_ context.Context, id int64, typ, token, _ string) (*v2.NodeAuth, error) {
	f.mu.Lock()
	f.seenAuth = true
	f.seenNodeID, f.seenNodeType, f.seenToken = id, typ, token
	f.mu.Unlock()
	if f.failAuth {
		return nil, v2.ErrUnauthorized
	}
	return &v2.NodeAuth{Server: f.server}, nil
}

func (f *fakeBackend) AuthenticateMachine(context.Context, string) (*v2.Machine, error) {
	if f.failAuth {
		return nil, v2.ErrUnauthorized
	}
	return f.machine, nil
}

func (f *fakeBackend) Enroll(_ context.Context, code, _, _, _ string) (*v2.EnrollResult, error) {
	if code != "good" {
		return nil, v2.ErrUnauthorized
	}
	return f.enroll, nil
}

func (f *fakeBackend) Users(context.Context, *db.Server) ([]v2.User, error) { return f.users, nil }
func (f *fakeBackend) Config(context.Context, *db.Server) (*v2.NodeConfig, error) {
	if f.config == nil {
		return &v2.NodeConfig{Protocol: "vless", ServerPort: 443}, nil
	}
	return f.config, nil
}
func (f *fakeBackend) Push(_ context.Context, _ *db.Server, data map[int64][2]int64) error {
	f.pushed = data
	return nil
}
func (f *fakeBackend) Alive(_ context.Context, _ *db.Server, data map[int64][]string) error {
	f.aliveData = data
	return nil
}
func (f *fakeBackend) AliveList(context.Context, *db.Server) (map[int64]int, error) {
	if f.alive == nil {
		return map[int64]int{}, nil
	}
	return f.alive, nil
}
func (f *fakeBackend) MachineConfig(context.Context, *v2.Machine, string, string, string) (*v2.MachineConfig, error) {
	if f.machineCfg == nil {
		return &v2.MachineConfig{LogLevel: "info", PullInterval: 60, Nodes: []v2.MachineNode{}}, nil
	}
	return f.machineCfg, nil
}
func (f *fakeBackend) ReportNodeErrors(_ context.Context, _ *v2.Machine, list []v2.NodeError) error {
	f.nodeErrors = list
	return nil
}
func (f *fakeBackend) AuditRules(context.Context, *db.Server) ([]v2.AuditRule, error) {
	return f.auditRules, nil
}
func (f *fakeBackend) ReportAudit(_ context.Context, _ *db.Server, records []v2.AuditRecord) error {
	f.auditRecords = records
	return nil
}
func (f *fakeBackend) ReportMetrics(_ context.Context, serverID int64, metrics *v2.Metrics) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.metrics == nil {
		f.metrics = map[int64]v2.Metrics{}
	}
	if metrics != nil {
		f.metrics[serverID] = *metrics
	}
	return nil
}

func testRouter(t *testing.T, b Backend) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	NewHandler(b).Register(r)
	return r
}

func request(t *testing.T, r http.Handler, method, path string, body string, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func newFake() *fakeBackend {
	server := &db.Server{ID: 7, Name: "hk-1", Protocol: "vless", Enabled: true}
	return &fakeBackend{
		server:  server,
		machine: &v2.Machine{ID: 3, Name: "machine-1", LogLevel: "info"},
		users:   []v2.User{{ID: 2, UUID: "u2", SpeedLimit: 100, DeviceLimit: 3}, {ID: 1, UUID: "u1"}},
		enroll:  &v2.EnrollResult{MachineID: 3, Token: "gvm_abc"},
	}
}

const nodeQuery = "?node_type=v2node&node_id=7&token=node-token"

func TestUniProxyUserJSONAndETag(t *testing.T) {
	b := newFake()
	r := testRouter(t, b)
	w := request(t, r, http.MethodGet, "/api/v1/server/UniProxy/user"+nodeQuery, "", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", w.Code, w.Body.String())
	}
	if got := w.Header().Get("Content-Type"); !strings.HasPrefix(got, "application/json") {
		t.Fatalf("content-type = %q", got)
	}
	var body struct {
		Users []v2.User `json:"users"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Users) != 2 || body.Users[0].UUID != "u2" || body.Users[1].ID != 1 {
		t.Fatalf("users = %+v", body.Users)
	}
	etag := w.Header().Get("ETag")
	if etag == "" {
		t.Fatal("missing ETag")
	}
	w2 := request(t, r, http.MethodGet, "/api/v1/server/UniProxy/user"+nodeQuery, "", map[string]string{"If-None-Match": `W/` + etag})
	if w2.Code != http.StatusNotModified || w2.Body.Len() != 0 {
		t.Fatalf("304 status = %d body=%q", w2.Code, w2.Body.String())
	}
	if !b.seenAuth || b.seenNodeID != 7 || b.seenNodeType != "v2node" || b.seenToken != "node-token" {
		t.Fatalf("auth args = %+v", b)
	}
}

func TestUniProxyUserMsgpack(t *testing.T) {
	b := newFake()
	r := testRouter(t, b)
	w := request(t, r, http.MethodGet, "/api/v1/server/UniProxy/user"+nodeQuery, "", map[string]string{"X-Response-Format": "msgpack"})
	if w.Code != http.StatusOK || !strings.Contains(w.Header().Get("Content-Type"), "application/x-msgpack") {
		t.Fatalf("status=%d type=%q body=%q", w.Code, w.Header().Get("Content-Type"), w.Body.String())
	}
	var body v2.UsersEnvelope
	if err := msgpack.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Users) != 2 || body.Users[0].ID != 2 {
		t.Fatalf("msgpack users = %+v", body.Users)
	}
	if strings.HasPrefix(w.Body.String(), "[") {
		t.Fatal("msgpack body unexpectedly starts with JSON")
	}
}

func TestUniProxyUnauthorizedIsBare404(t *testing.T) {
	b := newFake()
	b.failAuth = true
	r := testRouter(t, b)
	w := request(t, r, http.MethodGet, "/api/v1/server/UniProxy/user"+nodeQuery, "", nil)
	if w.Code != http.StatusNotFound {
		t.Fatalf("status = %d", w.Code)
	}
	if w.Body.Len() != 0 {
		t.Fatalf("unauthorized response must be empty, got %q", w.Body.String())
	}
}

func TestUniProxyPushAndAlivePayloads(t *testing.T) {
	b := newFake()
	r := testRouter(t, b)
	w := request(t, r, http.MethodPost, "/api/v1/server/UniProxy/push"+nodeQuery, `{"1":[10,20],"2":[30,40]}`, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("push status=%d body=%s", w.Code, w.Body.String())
	}
	if b.pushed[1] != [2]int64{10, 20} || b.pushed[2] != [2]int64{30, 40} {
		t.Fatalf("pushed = %+v", b.pushed)
	}
	w = request(t, r, http.MethodPost, "/api/v1/server/UniProxy/alive"+nodeQuery, `{"1":["1.2.3.4_7"]}`, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("alive status=%d body=%s", w.Code, w.Body.String())
	}
	if got := b.aliveData[1]; len(got) != 1 || got[0] != "1.2.3.4_7" {
		t.Fatalf("alive = %#v", b.aliveData)
	}
	w = request(t, r, http.MethodGet, "/api/v2/server/config"+nodeQuery, "", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("config status=%d body=%s", w.Code, w.Body.String())
	}
}

func TestNodeConfigETag(t *testing.T) {
	b := newFake()
	r := testRouter(t, b)
	w := request(t, r, http.MethodGet, "/api/v2/server/config"+nodeQuery, "", nil)
	if w.Code != http.StatusOK || w.Header().Get("ETag") == "" {
		t.Fatalf("config status=%d headers=%v", w.Code, w.Header())
	}
	etag := w.Header().Get("ETag")
	w2 := request(t, r, http.MethodGet, "/api/v2/server/config"+nodeQuery, "", map[string]string{"If-None-Match": etag})
	if w2.Code != http.StatusNotModified {
		t.Fatalf("second config status=%d", w2.Code)
	}
}

func TestPushInvalidBodyIs400(t *testing.T) {
	b := newFake()
	r := testRouter(t, b)
	w := request(t, r, http.MethodPost, "/api/v1/server/UniProxy/push"+nodeQuery, `[]`, nil)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
}

func TestMachineEnrollAndConfig(t *testing.T) {
	b := newFake()
	r := testRouter(t, b)
	w := request(t, r, http.MethodPost, "/api/v2/server/machine/enroll", `{"code":"good","hostname":"h","version":"v1"}`, nil)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"token":"gvm_abc"`) {
		t.Fatalf("enroll status=%d body=%s", w.Code, w.Body.String())
	}
	w = request(t, r, http.MethodPost, "/api/v2/server/machine/enroll", `{"code":"bad"}`, nil)
	if w.Code != http.StatusNotFound {
		t.Fatalf("bad enroll status=%d", w.Code)
	}
	w = request(t, r, http.MethodGet, "/api/v2/server/machine/config?version=v1", "", map[string]string{"Authorization": "Bearer gvm_abc"})
	if w.Code != http.StatusOK || w.Header().Get("ETag") == "" {
		t.Fatalf("machine config status=%d body=%s headers=%v", w.Code, w.Body.String(), w.Header())
	}
	etag := w.Header().Get("ETag")
	w2 := request(t, r, http.MethodGet, "/api/v2/server/machine/config?version=v1", "", map[string]string{"Authorization": "Bearer gvm_abc", "If-None-Match": etag})
	if w2.Code != http.StatusNotModified {
		t.Fatalf("machine config 304 status=%d", w2.Code)
	}
}

func TestNodeErrors(t *testing.T) {
	b := newFake()
	r := testRouter(t, b)
	w := request(t, r, http.MethodPost, "/api/v2/server/machine/node-errors", `{"errors":[{"node_id":7,"error":"port busy"}]}`, map[string]string{"Authorization": "Bearer gvm_abc"})
	if w.Code != http.StatusNoContent {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
	if len(b.nodeErrors) != 1 || b.nodeErrors[0].NodeID != 7 || b.nodeErrors[0].Error != "port busy" {
		t.Fatalf("node errors = %+v", b.nodeErrors)
	}
}

func TestAliveList(t *testing.T) {
	b := newFake()
	b.alive = map[int64]int{1: 3}
	r := testRouter(t, b)
	w := request(t, r, http.MethodGet, "/api/v1/server/UniProxy/alivelist"+nodeQuery, "", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("status=%d", w.Code)
	}
	var out struct {
		Alive map[int64]int `json:"alive"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.Alive[1] != 3 {
		t.Fatalf("alive = %v", out.Alive)
	}
}

func TestWrongClassAndBadActionAre404(t *testing.T) {
	b := newFake()
	r := testRouter(t, b)
	if w := request(t, r, http.MethodGet, "/api/v1/server/Deepbwork/user"+nodeQuery, "", nil); w.Code != http.StatusNotFound {
		t.Fatalf("wrong class status=%d", w.Code)
	}
	if w := request(t, r, http.MethodGet, "/api/v1/server/UniProxy/unknown"+nodeQuery, "", nil); w.Code != http.StatusNotFound {
		t.Fatalf("unknown action status=%d", w.Code)
	}
}

func TestBodyIsNotReadBeforeAuth(t *testing.T) {
	b := newFake()
	b.failAuth = true
	r := testRouter(t, b)
	// A body reader that fails the test if read would catch an auth bypass.
	body := &failReader{}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/server/UniProxy/push"+nodeQuery, body)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusNotFound || body.read {
		t.Fatalf("status=%d bodyRead=%v", w.Code, body.read)
	}
}

type failReader struct{ read bool }

func (f *failReader) Read([]byte) (int, error) { f.read = true; return 0, errors.New("must not read") }
func (f *failReader) Close() error             { return nil }

func TestMachineConfigFailureDoesNotLeak(t *testing.T) {
	b := newFake()
	b.failAuth = true
	r := testRouter(t, b)
	w := request(t, r, http.MethodGet, "/api/v2/server/machine/config", "", map[string]string{"Authorization": "Bearer gvm_x"})
	if w.Code != http.StatusNotFound || w.Body.Len() != 0 {
		t.Fatalf("status=%d body=%q", w.Code, w.Body.String())
	}
}

func TestAuditRulesAndReport(t *testing.T) {
	f := newFake()
	f.auditRules = []v2.AuditRule{{ID: 7, Action: "block", Match: []string{"domain:bad.example"}}}
	r := testRouter(t, f)
	base := "/api/v1/server/UniProxy/audit?node_type=v2node&node_id=7&token=node-token"
	w := request(t, r, http.MethodGet, base, "", nil)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"id":7`) ||
		!strings.Contains(w.Body.String(), `"match":["domain:bad.example"]`) {
		t.Fatalf("audit rules = %d %s", w.Code, w.Body.String())
	}
	etag := w.Header().Get("ETag")
	if etag == "" {
		t.Fatal("missing audit ETag")
	}
	if w := request(t, r, http.MethodGet, base, "", map[string]string{"If-None-Match": etag}); w.Code != http.StatusNotModified {
		t.Fatalf("conditional audit = %d", w.Code)
	}
	body := `{"records":[{"user_id":2,"rule_id":7,"action":"block","target":"bad.example:443","network":"tcp","ip":"1.2.3.4","count":3,"time":1700000000}]}`
	if w := request(t, r, http.MethodPost, base, body, nil); w.Code != http.StatusOK ||
		len(f.auditRecords) != 1 || f.auditRecords[0].Count != 3 || f.auditRecords[0].RuleID != 7 {
		t.Fatalf("report audit = %d %s records=%+v", w.Code, w.Body.String(), f.auditRecords)
	}
	if w := request(t, r, http.MethodPost, base, `{"records":[{"user_id":2,"unknown":1}]}`, nil); w.Code != http.StatusBadRequest {
		t.Fatalf("unknown audit field = %d", w.Code)
	}
}

func TestUniProxyRejectsOversizedReport(t *testing.T) {
	b := newFake()
	r := testRouter(t, b)
	big := strings.Repeat("x", int(maxNodeReportBody)+1)
	w := request(t, r, http.MethodPost, "/api/v1/server/UniProxy/push"+nodeQuery, big, nil)
	if w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413, body=%s", w.Code, w.Body.String())
	}
}

type blockingPushBackend struct {
	*fakeBackend
	started chan struct{}
	release chan struct{}
}

func (b *blockingPushBackend) Push(context.Context, *db.Server, map[int64][2]int64) error {
	b.started <- struct{}{}
	<-b.release
	return nil
}

func TestUniProxyBoundsConcurrentReports(t *testing.T) {
	oldWait := nodeReportWait
	nodeReportWait = 50 * time.Millisecond
	t.Cleanup(func() { nodeReportWait = oldWait })

	b := &blockingPushBackend{fakeBackend: newFake(), started: make(chan struct{}, 2), release: make(chan struct{})}
	r := testRouter(t, b)
	var wg sync.WaitGroup
	for i := 0; i < nodeReportConcurrency; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			request(t, r, http.MethodPost, "/api/v1/server/UniProxy/push"+nodeQuery, "{}", nil)
		}()
	}
	<-b.started
	<-b.started
	w := request(t, r, http.MethodPost, "/api/v1/server/UniProxy/push"+nodeQuery, "{}", nil)
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("status = %d, want 429, body=%s", w.Code, w.Body.String())
	}
	close(b.release)
	wg.Wait()
}

func TestUniProxyAuditRejectsOversizedReport(t *testing.T) {
	b := newFake()
	r := testRouter(t, b)
	big := strings.Repeat(" ", int(maxNodeReportBody)+1)
	w := request(t, r, http.MethodPost, "/api/v1/server/UniProxy/audit"+nodeQuery, big, nil)
	if w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413, body=%s", w.Code, w.Body.String())
	}
}

func TestUniProxyPushRejectsNegativeAndOverflow(t *testing.T) {
	for _, body := range []string{
		`{"1":[-1,0]}`,
		`{"1":[0,-1]}`,
		`{"1":["3","-9"]}`,
		`{"1":[9223372036854775808,0]}`,
	} {
		b := newFake()
		r := testRouter(t, b)
		w := request(t, r, http.MethodPost, "/api/v1/server/UniProxy/push"+nodeQuery, body, nil)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("body %s status=%d response=%s", body, w.Code, w.Body.String())
		}
		if b.pushed != nil {
			t.Fatalf("body %s reached the traffic service: %v", body, b.pushed)
		}
	}
}

func TestUniProxyAliveCapsIPsPerUser(t *testing.T) {
	b := newFake()
	r := testRouter(t, b)
	var body strings.Builder
	body.WriteString(`{"1":[`)
	for i := 0; i < 256+4; i++ {
		if i > 0 {
			body.WriteByte(',')
		}
		body.WriteString(`"10.0.` + strconv.Itoa(i/250) + `.` + strconv.Itoa(i%250+1) + `"`)
	}
	body.WriteString(`]}`)
	w := request(t, r, http.MethodPost, "/api/v1/server/UniProxy/alive"+nodeQuery, body.String(), nil)
	if w.Code != http.StatusOK {
		t.Fatalf("alive status=%d body=%s", w.Code, w.Body.String())
	}
	if got := len(b.aliveData[1]); got != 256 {
		t.Fatalf("alive IPs = %d, want 256", got)
	}
}

type invalidReportBackend struct{ *fakeBackend }

func (invalidReportBackend) Push(context.Context, *db.Server, map[int64][2]int64) error {
	return service.ErrInvalidReport
}

func TestUniProxyPushMapsServiceInvalidReportTo400(t *testing.T) {
	b := &invalidReportBackend{fakeBackend: newFake()}
	r := testRouter(t, b)
	w := request(t, r, http.MethodPost, "/api/v1/server/UniProxy/push"+nodeQuery, `{"1":[4398046511104,0]}`, nil)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
}

func TestNodeConfigOxriftFieldsAndETag(t *testing.T) {
	b := newFake()
	b.config = &v2.NodeConfig{
		Protocol: "vless", ServerPort: 443,
		OxriftRouting:   json.RawMessage(`{"schema_version":1,"outbounds":{"direct":{"protocol":"direct"}},"routing":{"default_outbound":"direct"}}`),
		OxriftMultiplex: json.RawMessage(`{"enabled":true,"protocols":["h2mux"]}`),
	}
	r := testRouter(t, b)
	w := request(t, r, http.MethodGet, "/api/v2/server/config"+nodeQuery, "", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	routing, ok := body["oxrift_routing"].(map[string]any)
	if !ok || routing["schema_version"] != float64(1) {
		t.Fatalf("oxrift_routing = %#v", body["oxrift_routing"])
	}
	if _, ok := body["oxrift_multiplex"].(map[string]any); !ok {
		t.Fatalf("oxrift_multiplex = %#v", body["oxrift_multiplex"])
	}
	first := w.Header().Get("ETag")
	if first == "" {
		t.Fatal("missing ETag")
	}
	b.config = &v2.NodeConfig{
		Protocol: "vless", ServerPort: 443,
		OxriftRouting: json.RawMessage(`{"schema_version":1,"outbounds":{"direct":{"protocol":"direct"},"block":{"protocol":"reject"}},"routing":{"default_outbound":"direct"}}`),
	}
	w = request(t, r, http.MethodGet, "/api/v2/server/config"+nodeQuery, "", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("second status=%d body=%s", w.Code, w.Body.String())
	}
	if second := w.Header().Get("ETag"); second == "" || second == first {
		t.Fatalf("ETag did not change after policy update: %q -> %q", first, second)
	}
}

func TestConfigMetricsQueryIsRecorded(t *testing.T) {
	b := newFake()
	r := testRouter(t, b)
	metrics := `{"cpu":12.5,"cpu_cores":4,"mem_used":100,"mem_total":200,"disk_used":10,"disk_total":20,"uptime":30,"v4":"203.0.113.9"}`
	w := request(t, r, http.MethodGet, "/api/v2/server/config"+nodeQuery+"&metrics="+url.QueryEscape(metrics), "", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
	got, ok := b.metrics[7]
	if !ok || got.CPU != 12.5 || got.MemUsed != 100 || got.MemTotal != 200 || got.DiskUsed != 10 || got.DiskTotal != 20 || got.Uptime != 30 {
		t.Fatalf("node metrics = %+v", got)
	}
	// Malformed or oversized metrics must not break the config response.
	for _, raw := range []string{"%7Bbad", strings.Repeat("x", maxMetricsQuery+1)} {
		w = request(t, r, http.MethodGet, "/api/v2/server/config"+nodeQuery+"&metrics="+raw, "", nil)
		if w.Code != http.StatusOK {
			t.Fatalf("bad metrics status=%d body=%s", w.Code, w.Body.String())
		}
	}
}

func TestMachineConfigMetricsRecordedForAssignedNodes(t *testing.T) {
	b := newFake()
	b.machineCfg = &v2.MachineConfig{LogLevel: "info", PullInterval: 60, Nodes: []v2.MachineNode{{NodeID: 7}, {NodeID: 8}}}
	r := testRouter(t, b)
	metrics := `{"cpu":33.3,"mem_used":1,"mem_total":2,"disk_used":3,"disk_total":4,"uptime":5}`
	w := request(t, r, http.MethodGet, "/api/v2/server/machine/config?metrics="+url.QueryEscape(metrics), "", map[string]string{"Authorization": "Bearer gvm_abc"})
	if w.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
	for _, id := range []int64{7, 8} {
		got, ok := b.metrics[id]
		if !ok || got.CPU != 33.3 || got.Uptime != 5 {
			t.Fatalf("machine metrics[%d] = %+v", id, got)
		}
	}
}
